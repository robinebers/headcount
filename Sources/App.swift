import SwiftUI

@main @MainActor
final class HeadcountApp: NSObject, NSApplicationDelegate, NSMenuDelegate {
    private static let delegate = HeadcountApp()
    private let monitor = Monitor()
    private let item = NSStatusBar.system.statusItem(withLength: NSStatusItem.variableLength)
    private var shownBadge: Int?

    static func main() {
        NSApplication.shared.delegate = delegate
        NSApplication.shared.run()
    }

    func applicationDidFinishLaunching(_: Notification) {
        item.menu = NSMenu()
        item.menu?.delegate = self
        showBadge()
        monitor.onRead = { [weak self] in self?.showBadge() }
    }

    /// Counts what is orange or red in the menu.
    private func showBadge() {
        let badge = monitor.highCount
        guard badge != shownBadge else { return }
        shownBadge = badge
        item.button?.image = StatusIcon.image(badge: badge)
    }

    /// Fills the menu only while it is open, so that nothing is drawn while it is closed.
    func menuNeedsUpdate(_ menu: NSMenu) {
        menu.removeAllItems()
        let others = monitor.others.sorted { $0.value.name.localizedStandardCompare($1.value.name) == .orderedAscending }
        let view = NSHostingView(rootView: MenuView(monitor: monitor, others: others.map(\.key)))
        view.frame.size = view.fittingSize
        menu.addItem(NSMenuItem())
        menu.items[0].view = view
        menu.addItem(.separator())
        for (_, mac) in others where mac.isLive {
            let open = menu.addItem(withTitle: "Open \(mac.name) Screen", action: #selector(openScreen), keyEquivalent: "")
            open.target = self
            open.representedObject = URL(string: "vnc://\(mac.ip)")
        }
        menu.addItem(.separator())
        menu.addItem(withTitle: "Quit Headcount", action: #selector(NSApplication.terminate), keyEquivalent: "q")
    }

    func menuDidClose(_ menu: NSMenu) {
        menu.items.first?.view = nil
    }

    @objc private func openScreen(_ sender: NSMenuItem) {
        if let url = sender.representedObject as? URL { NSWorkspace.shared.open(url) }
    }
}

struct MenuView: View {
    let monitor: Monitor
    /// Fixed when the menu opens, because an open menu does not resize well.
    let others: [String]

    var body: some View {
        VStack(alignment: .leading, spacing: 12) {
            MacView(name: monitor.name, isLive: true, reading: monitor.reading)
            ForEach(others, id: \.self) { id in
                if let mac = monitor.others[id] {
                    Divider()
                    MacView(name: mac.name, isLive: mac.isLive, reading: mac.reading)
                }
            }
            if others.isEmpty {
                Text("Open Headcount on another Mac to see it here.").foregroundStyle(.secondary)
            }
        }
        .font(.callout)
        .padding(.horizontal, 14)
        .padding(.vertical, 8)
        .frame(width: 310)
    }
}

struct MacView: View {
    let name: String
    let isLive: Bool
    let reading: Reading

    var body: some View {
        VStack(alignment: .leading, spacing: 6) {
            HStack {
                Text(name).font(.headline).lineLimit(1)
                Spacer()
                Circle().fill(isLive ? .green : .orange).frame(width: 7, height: 7)
                Text(isLive ? "Live" : "Outdated").foregroundStyle(.secondary)
            }
            Group {
                let temperature = reading.temperature ?? 0
                let memory = Double(reading.memoryUsed) / Double(max(reading.memoryTotal, 1))
                let disk = 1 - Double(reading.diskFree) / Double(max(reading.diskTotal, 1))
                row("Temperature", temperature / 110, degrees(reading.temperature), reading.temperatureLevel)
                row("CPU", reading.cpu, reading.cpu.formatted(.percent.precision(.fractionLength(0))), reading.cpuLevel)
                row("Memory", memory, "\(reading.memoryUsed >> 30) of \(reading.memoryTotal >> 30) GB", reading.memoryLevel)
                row("Disk", disk, "\(reading.diskFree.formatted(.byteCount(style: .file))) free", reading.diskLevel)
            }
            .opacity(isLive ? 1 : 0.5)
        }
    }

    private func row(_ title: String, _ value: Double, _ text: String, _ level: Reading.Level) -> some View {
        let warning: Color? = level == .critical ? .red : level == .high ? .orange : nil
        return HStack {
            Text(title).foregroundStyle(.secondary).frame(width: 80, alignment: .leading)
            // Not ProgressView: in a menu it mixes gray and colored bars.
            GeometryReader { space in
                Capsule().fill(.quaternary)
                Capsule().fill(warning ?? .accentColor).frame(width: space.size.width * min(max(value, 0), 1))
            }
            .frame(height: 6)
            Text(text).monospacedDigit().foregroundStyle(warning ?? .primary).frame(width: 104, alignment: .trailing)
        }
    }
}

func degrees(_ value: Double?) -> String {
    value.map { "\($0.formatted(.number.precision(.fractionLength(0))))°" } ?? "–°"
}
