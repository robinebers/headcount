import Foundation

/// Tailscale does not carry broadcasts, so its Macs are greeted one by one.
enum Tailscale {
    private struct Status: Decodable {
        struct Peer: Decodable {
            let OS: String
            let Online: Bool
            let TailscaleIPs: [String]?
        }
        let Peer: [String: Peer]
    }

    private static let paths = ["/usr/local/bin/tailscale", "/opt/homebrew/bin/tailscale", "/Applications/Tailscale.app/Contents/MacOS/Tailscale"]

    /// The addresses of the Macs that are online. Empty without Tailscale.
    @concurrent static func macs() async -> [String] {
        guard let path = paths.first(where: FileManager.default.isExecutableFile) else { return [] }
        let process = Process(), output = Pipe()
        process.executableURL = URL(filePath: path)
        process.arguments = ["status", "--json"]
        process.environment = ["TAILSCALE_BE_CLI": "1"] // Otherwise the app's own binary opens the app.
        process.standardOutput = output
        process.standardError = FileHandle.nullDevice
        guard (try? process.run()) != nil, let data = try? output.fileHandleForReading.readToEnd(),
              let status = try? JSONDecoder().decode(Status.self, from: data) else { return [] }
        return status.Peer.values.filter { ($0.OS == "macOS" || $0.OS == "linux") && $0.Online }
            .compactMap { $0.TailscaleIPs?.first { $0.contains(".") } }
    }
}
