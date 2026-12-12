package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"path"
	"regexp"
	"strings"
	"time"
)

var cfAccount = regexp.MustCompile("^[a-fA-F0-9]{32}$")
var cfWorker = regexp.MustCompile("^grove-[a-f0-9]{16}$")
var cfDomain = regexp.MustCompile("^[a-z0-9][a-z0-9-]{0,62}$")

type cloudflare struct {
	client                 *http.Client
	account, worker, token string
}

type cfResult struct {
	JWT       string
	Buckets   [][]string
	Subdomain string
	Enabled   bool
}

func (cf cloudflare) request(ctx context.Context, method, endpoint, token, kind string, data []byte) (cfResult, error) {
	var envelope struct {
		Success bool
		Result  cfResult
		Errors  []struct{ Code int }
	}
	req, err := http.NewRequestWithContext(ctx, method, "https://api.cloudflare.com/client/v4/accounts/"+cf.account+"/workers/"+endpoint, bytes.NewReader(data))
	if err != nil {
		return cfResult{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	if kind != "" {
		req.Header.Set("Content-Type", kind)
	}
	resp, err := cf.client.Do(req)
	if err != nil {
		return cfResult{}, fmt.Errorf("Cloudflare did not respond. Check your connection and the Workers dashboard before retrying.")
	}
	defer resp.Body.Close()
	err = json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&envelope)
	if err != nil || resp.StatusCode/100 != 2 || !envelope.Success {
		if resp.StatusCode == 401 || resp.StatusCode == 403 {
			return cfResult{}, fmt.Errorf("Check the account ID and Workers Scripts edit permission on your Cloudflare token.")
		}
		if endpoint == "subdomain" && resp.StatusCode == 404 {
			return cfResult{}, fmt.Errorf("Set up a workers.dev subdomain in the Cloudflare dashboard first.")
		}
		code := 0
		if len(envelope.Errors) > 0 {
			code = envelope.Errors[0].Code
		}
		return cfResult{}, fmt.Errorf("Cloudflare rejected %s (HTTP %d, code %d). Check Workers & Pages.", endpoint, resp.StatusCode, code)
	}
	return envelope.Result, nil
}

func singleAssetUpload(jwt string) bool {
	parts := strings.Split(jwt, ".")
	if len(parts) != 3 {
		return false
	}
	data, _ := base64.RawURLEncoding.DecodeString(parts[1])
	var flags struct {
		Single bool `json:"wrangler_single_asset_uploads"`
	}
	return json.Unmarshal(data, &flags) == nil && flags.Single
}

type cfAsset struct {
	Hash string `json:"hash"`
	Size int    `json:"size"`
}

func assetType(name string) string {
	switch path.Ext(name) {
	case ".css":
		return "text/css; charset=utf-8"
	case ".js":
		return "text/javascript; charset=utf-8"
	}
	return "text/html; charset=utf-8"
}

// https://developers.cloudflare.com/workers/static-assets/direct-upload/
// Build the full manifest from the immutable review, never from a folder.
// A missing path consequently drops out of the next public deployment.
func (cf cloudflare) deploy(ctx context.Context, s *siteSnapshot) (string, error) {
	if !cfAccount.MatchString(cf.account) || !cfWorker.MatchString(cf.worker) || cf.token == "" {
		return "", fmt.Errorf("Check the Cloudflare account ID, site and token.")
	}
	if len(s.files) > 20000 {
		return "", fmt.Errorf("This site exceeds the free plan's 20,000 file limit.")
	}
	manifest := map[string]cfAsset{}
	files := map[string]string{}
	for name, data := range s.files {
		if len(data) > 25<<20 {
			return "", fmt.Errorf("%s exceeds Cloudflare's 25 MiB file limit", name)
		}
		h := sha256.New()
		h.Write([]byte(path.Ext(name) + "\x00"))
		h.Write(data)
		hash := fmt.Sprintf("%x", h.Sum(nil)[:16])
		manifest["/"+name] = cfAsset{hash, len(data)}
		files[hash] = name
	}
	domain, err := cf.request(ctx, "GET", "subdomain", cf.token, "", nil)
	if err != nil {
		return "", err
	}
	if !cfDomain.MatchString(domain.Subdomain) {
		return "", fmt.Errorf("Set up your workers.dev subdomain first.")
	}
	script := "scripts/" + cf.worker
	body, _ := json.Marshal(map[string]any{"manifest": manifest})
	session, err := cf.request(ctx, "POST", script+"/assets-upload-session", cf.token, "application/json", body)
	if err != nil {
		return "", err
	}
	if session.JWT == "" {
		return "", fmt.Errorf("Missing Cloudflare upload token")
	}
	complete := session.JWT
	if len(session.Buckets) > 0 {
		complete = ""
	}
	single := singleAssetUpload(session.JWT)
	for _, bucket := range session.Buckets {
		var buf bytes.Buffer
		w := multipart.NewWriter(&buf)
		for _, hash := range bucket {
			name, ok := files[hash]
			if !ok {
				return "", fmt.Errorf("Unexpected file in Cloudflare upload request")
			}
			if single {
				r, err := cf.request(ctx, "POST", "assets/upload/"+hash, session.JWT, assetType(name), s.files[name])
				if err != nil {
					return "", err
				}
				if r.JWT != "" {
					complete = r.JWT
				}
				continue
			}
			header := textproto.MIMEHeader{}
			header.Set("Content-Type", assetType(name))
			header.Set("Content-Disposition", fmt.Sprintf(`form-data; name="%s"; filename="%s"`, hash, hash))
			part, err := w.CreatePart(header)
			if err != nil {
				return "", err
			}
			encoder := base64.NewEncoder(base64.StdEncoding, part)
			if _, err = encoder.Write(s.files[name]); err != nil {
				return "", err
			}
			if err = encoder.Close(); err != nil {
				return "", err
			}
		}
		if single {
			continue
		}
		if err := w.Close(); err != nil {
			return "", err
		}
		r, err := cf.request(ctx, "POST", "assets/upload?base64=true", session.JWT, w.FormDataContentType(), buf.Bytes())
		if err != nil {
			return "", err
		}
		if r.JWT != "" {
			complete = r.JWT
		}
	}
	if complete == "" {
		return "", fmt.Errorf("Cloudflare did not confirm all files. Review and retry.")
	}
	// Assets only. No user script, functions, external dependencies or bindings.
	meta, _ := json.Marshal(map[string]any{"assets": map[string]any{"jwt": complete, "config": map[string]string{"html_handling": "auto-trailing-slash"}}})
	var buf bytes.Buffer
	w := multipart.NewWriter(&buf)
	if err := w.WriteField("metadata", string(meta)); err != nil {
		return "", err
	}
	if err := w.Close(); err != nil {
		return "", err
	}
	if _, err = cf.request(ctx, "PUT", script, cf.token, w.FormDataContentType(), buf.Bytes()); err != nil {
		return "", err
	}
	sub, err := cf.request(ctx, "POST", script+"/subdomain", cf.token, "application/json", []byte(`{"enabled":true,"previews_enabled":false}`))
	if err != nil {
		return "", fmt.Errorf("Files uploaded. Check workers.dev access. %w", err)
	}
	if !sub.Enabled {
		return "", fmt.Errorf("Files uploaded but workers.dev is disabled. Check your dashboard.")
	}
	return "https://" + cf.worker + "." + domain.Subdomain + ".workers.dev", nil
}

func (a *app) startPublish() {
	p := &a.publish
	id := strings.TrimSpace(p.site.Account)
	if !cfAccount.MatchString(id) || strings.TrimSpace(p.token) == "" {
		p.message = "Enter your 32-character Cloudflare account ID and API token."
		return
	}
	if p.pending != nil || p.review == nil {
		return
	}
	client := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	cf := cloudflare{client, id, p.site.Worker, strings.TrimSpace(p.token)}
	p.site.Account = id
	p.token = ""
	a.savePublish()
	result := make(chan publishResult, 1)
	p.pending = result
	snapshot := p.review
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Minute)
		defer cancel()
		url, err := cf.deploy(ctx, snapshot)
		result <- publishResult{url, err}
	}()
}
