package main

import (
	"encoding/json"
	"errors"
	"os"
	"regexp"
	"strings"
	"time"
	"unicode"

	"github.com/egoist/mygo/ui"
	"grove/core"
)

// defaultAgentSettings are the owner's edits to the built-in @agent. Its id,
// handle and engine stay fixed so that older notes and replies keep resolving.
type defaultAgentSettings struct {
	Access agentAccess `json:",omitzero"`
	Name   string      `json:",omitempty"`
	Role   string      // kept even when empty: an emptied description stays empty
	Avatar string      `json:",omitempty"`
	Model  string      `json:",omitempty"`
	Effort string      `json:",omitempty"`
}

// agentEffortName is the shape of a reasoning level as providers name them
// (none, minimal, low, medium, high, xhigh, max). Grove never offers a level
// the selected model did not report.
var agentEffortName = regexp.MustCompile(`^[a-z]{1,16}$`)

// claudeEffortOrder is the order of the levels the Claude models list reports.
var claudeEffortOrder = []string{"low", "medium", "high", "xhigh", "max"}

const avatarImagePrefix = "image:"

func (s *dailyState) builtInAgent() agentProfile {
	p := defaultAgent()
	if s == nil || s.DefaultAgent == nil {
		return p
	}
	d := s.DefaultAgent
	if d.Name != "" {
		p.Name = d.Name
	}
	if d.Access.Level != "" {
		p.Access = d.Access
	}
	p.Role, p.Avatar, p.Model, p.Effort = d.Role, d.Avatar, d.Model, d.Effort
	return p
}

// saveDefaultAgent stores the built-in agent's name, description, avatar,
// model and reasoning level. Matching the defaults again removes the entry.
func (s *dailyState) saveDefaultAgent(p agentProfile) (agentProfile, error) {
	p.Name = strings.TrimSpace(p.Name)
	if p.Name == "" || runeLen(p.Name) > 100 || strings.ContainsAny(p.Name, "\r\n") {
		return p, errors.New("Enter a display name of up to 100 characters on one line.")
	}
	if err := checkAgentIdentity(&p); err != nil {
		return p, err
	}
	base := defaultAgent()
	if p.Access == base.Access {
		p.Access = agentAccess{}
	}
	if err := p.Access.validate(); err != nil {
		return p, err
	}
	next := &defaultAgentSettings{Access: p.Access, Name: p.Name, Role: p.Role, Avatar: p.Avatar, Model: p.Model, Effort: p.Effort}
	if *next == (defaultAgentSettings{Name: base.Name, Role: base.Role}) {
		next = nil
	}
	before := s.DefaultAgent
	s.DefaultAgent = next
	if err := s.persist(); err != nil {
		s.DefaultAgent = before
		return p, err
	}
	return s.builtInAgent(), nil
}

// checkAgentIdentity validates the fields every agent shares: description,
// model, reasoning level and avatar.
func checkAgentIdentity(p *agentProfile) error {
	p.Role, p.Model = strings.TrimSpace(p.Role), strings.TrimSpace(p.Model)
	p.Avatar, p.Effort = strings.TrimSpace(p.Avatar), strings.TrimSpace(p.Effort)
	if runeLen(p.Role) > 160 || strings.ContainsAny(p.Role, "\r\n") {
		return errors.New("Enter a description of up to 160 characters on one line.")
	}
	if runeLen(p.Model) > 160 || strings.ContainsAny(p.Model, "\r\n") {
		return errors.New("Use up to 160 characters on one line for the model ID.")
	}
	if p.Effort != "" && !agentEffortName.MatchString(p.Effort) {
		return errors.New("Choose a reasoning level the model offers.")
	}
	if !validAvatar(p.Avatar) {
		return errors.New("Use one emoji or choose a PNG or JPEG image for the avatar.")
	}
	return nil
}

// validAvatar accepts nothing, an image in the graph's image folder, or a
// short run of symbols with no spaces, letters or digits from ASCII (one
// emoji, including joined and flagged sequences).
func validAvatar(avatar string) bool {
	if avatar == "" {
		return true
	}
	if name, ok := strings.CutPrefix(avatar, avatarImagePrefix); ok {
		return imageName.MatchString(name)
	}
	if runeLen(avatar) > 12 || len(avatar) > 64 {
		return false
	}
	for _, r := range avatar {
		if r < 0x80 || unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func claudeEfforts(raw map[string]json.RawMessage) []string {
	var supported bool
	if json.Unmarshal(raw["supported"], &supported) != nil || !supported {
		return nil
	}
	var levels []string
	for _, level := range claudeEffortOrder {
		var item struct{ Supported bool }
		if json.Unmarshal(raw[level], &item) == nil && item.Supported {
			levels = append(levels, level)
		}
	}
	return levels
}

type claudeOutput struct {
	Effort string `json:"effort"`
}

func effortLabel(level string) string {
	switch level {
	case "xhigh":
		return "Extra high"
	case "":
		return "Default"
	}
	return strings.ToUpper(level[:1]) + level[1:]
}

// agentEffortModel is the catalog entry a run would use: the chosen model,
// or the provider's default (Codex marks one; Claude takes the newest).
func agentEffortModel(provider agentProviderStatus, engine, model string) (agentModel, bool) {
	for i, m := range provider.Models {
		if model != "" && m.ID == model || model == "" && (m.IsDefault || engine == claudeAgent && i == 0) {
			return m, true
		}
	}
	return agentModel{}, false
}

// agentAvatar draws the agent's avatar as a round mark of the given size. No
// avatar draws nothing, so the row looks as it did before avatars.
func (a *app) agentAvatar(c *ui.Context, avatar string, size float32) {
	if avatar == "" {
		return
	}
	mark := ui.Row(c.Key("avatar")).Size(size, size).Radius(size / 2).Shrink(0).Center().Role(ui.RoleImage).Label("Avatar")
	if name, ok := strings.CutPrefix(avatar, avatarImagePrefix); ok {
		if bmp := a.avatarBitmap(name); bmp != nil {
			mark.Children(func() { ui.Image(c, bmp).Size(size, size).Fit(ui.Cover).Radius(size / 2) })
			return
		}
		mark.Border(1, a.th.taskRim) // a missing image keeps its place as an empty ring
		return
	}
	style := tsUI // reply rows (14)
	switch {
	case size >= 30:
		style = tsTitle // the form's preview
	case size >= 18:
		style = tsBody // the Agents list and the agent note title
	}
	mark.Children(func() {
		style.on(ui.Text(c, avatar)).SingleLine()
	})
}

// replyAvatar marks an agent's reply row with its avatar, small and before
// the @handle, when the agent has one.
func (a *app) replyAvatar(c *ui.Context, b *core.Block, lh float32) {
	if a.daily == nil || b.ID == "" {
		return
	}
	author, ok := a.daily.ReplyAuthors[b.ID]
	if !ok {
		return
	}
	who, ok := a.daily.agentProfileByID(author.ProfileID)
	if !ok || who.Avatar == "" {
		return
	}
	ui.Row(c.Key("reply avatar")).Height(lh).AlignItems(ui.Center).Padding(0, 6, 0, 0).Shrink(0).Children(func() {
		a.agentAvatar(c, who.Avatar, 14)
	})
}

func (a *app) avatarBitmap(name string) *ui.Bitmap {
	key := "avatar:" + name
	if bmp, seen := a.images[key]; seen {
		return bmp
	}
	var bmp *ui.Bitmap
	if root, err := os.OpenRoot(a.dir); err == nil {
		if data, err := readImageAsset(root, name); err == nil {
			bmp, _ = ui.DecodeBitmapScaled(data, 96)
		}
		_ = root.Close()
	}
	a.cacheImage(key, bmp)
	return bmp
}

type avatarSelection struct {
	draftID string
	done    chan avatarResult
}

type avatarResult struct {
	file attachedFile
	err  error
	none bool
}

// chooseAvatar opens the image picker off the UI thread. The picked image is
// copied into the graph's image folder once it returns.
func (a *app) chooseAvatar(draftID string) {
	if a.avatarSelection != nil || a.pickAvatar == nil {
		return
	}
	done := make(chan avatarResult, 1)
	a.avatarSelection = &avatarSelection{draftID: draftID, done: done}
	choose := a.pickAvatar
	go func() {
		path := choose()
		if path == "" {
			done <- avatarResult{none: true}
			return
		}
		file, err := selectAttachment(path)
		if err == nil && file.property != imageProperty {
			err = errors.New("Choose a PNG or JPEG image.")
		}
		done <- avatarResult{file: file, err: err}
	}()
}

func (a *app) avatarTick(c *ui.Context) {
	selection := a.avatarSelection
	if selection == nil {
		return
	}
	select {
	case result := <-selection.done:
		a.avatarSelection = nil
		s := a.daily
		if result.none || s == nil || s.agentDraft.Engine == "" || s.agentDraft.ID != selection.draftID {
			return
		}
		if result.err != nil {
			s.agentError = result.err.Error()
			return
		}
		root, err := os.OpenRoot(a.dir)
		if err == nil {
			err = saveAttachment(root, result.file)
			_ = root.Close()
		}
		if err != nil {
			s.agentError = "Could not copy the image into this graph."
			return
		}
		s.agentDraft.Avatar, s.agentError = avatarImagePrefix+result.file.asset, ""
		delete(a.images, "avatar:"+result.file.asset) // decode at avatar size on first draw
		c.Invalidate()
	default:
		c.After(100 * time.Millisecond)
	}
}
