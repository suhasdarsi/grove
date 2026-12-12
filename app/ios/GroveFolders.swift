import UIKit
import UniformTypeIdentifiers

// Keep the security scope alive for the active graph. A new grant replaces
// the old one only after Go has finished saving and switching folders.
final class GroveFolders: NSObject, MyGoPlugin, UIDocumentPickerDelegate {
    private var pending: PluginReply?
    private var grants: [String: URL] = [:]

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        switch method {
        case "pick":
            guard pending == nil else { reply(.failure(PluginFailure("Busy"))); return }
            pending = reply
            let picker = UIDocumentPickerViewController(forOpeningContentTypes: [.folder], asCopy: false)
            picker.delegate = self
            PluginHost.present(picker)
        case "restore":
            guard let text = args["bookmark"] as? String, let data = Data(base64Encoded: text) else {
                reply(.failure(PluginFailure("Bookmark", "Choose the folder again.")))
                return
            }
            do {
                var stale = false
                let url = try URL(resolvingBookmarkData: data, options: [], relativeTo: nil,
                                  bookmarkDataIsStale: &stale)
                grant(url, reply)
            } catch { reply(.failure(PluginFailure("Bookmark", error.localizedDescription))) }
        case "release":
            if let token = args["token"] as? String {
                grants.removeValue(forKey: token)?.stopAccessingSecurityScopedResource()
            }
            reply(.success(nil))
        default: reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    func documentPickerWasCancelled(_ controller: UIDocumentPickerViewController) {
        let reply = pending
        pending = nil
        reply?(.success([:] as [String: String]))
    }

    func documentPicker(_ controller: UIDocumentPickerViewController, didPickDocumentsAt urls: [URL]) {
        guard let reply = pending else { return }
        pending = nil
        guard let url = urls.first else { reply(.success([:] as [String: String])); return }
        grant(url, reply)
    }

    private func grant(_ url: URL, _ reply: PluginReply) {
        guard url.startAccessingSecurityScopedResource() else {
            reply(.failure(PluginFailure("Access", "Choose the folder again in Files.")))
            return
        }
        do {
            let data = try url.bookmarkData(options: .minimalBookmark, includingResourceValuesForKeys: nil, relativeTo: nil)
            let token = UUID().uuidString
            grants[token] = url
            reply(.success(["path": url.path, "bookmark": data.base64EncodedString(), "token": token]))
        } catch {
            url.stopAccessingSecurityScopedResource()
            reply(.failure(PluginFailure("Bookmark", error.localizedDescription)))
        }
    }
}
