import SwiftUI

/// The menu bar icon, with the number of high readings as a badge cut out of its corner.
struct StatusIcon: View {
    let badge: Int

    @MainActor static func image(badge: Int) -> NSImage? {
        let renderer = ImageRenderer(content: StatusIcon(badge: badge))
        renderer.scale = 2
        let image = renderer.nsImage
        image?.isTemplate = true
        image?.accessibilityDescription = badge == 0 ? "Headcount" : "Headcount, high readings: \(badge)"
        return image
    }

    var body: some View {
        Image(systemName: "fanblades.fill")
            .resizable()
            .scaledToFit()
            .frame(height: 17.5)
            // Always leaves room for the badge, so that the icons next to it never move.
            .frame(width: 26, height: 20)
            .overlay(alignment: .bottomTrailing) {
                if badge > 0 { number }
            }
            .foregroundStyle(.black)
            .compositingGroup()
    }

    private var number: some View {
        ZStack {
            Capsule().padding(-1.25).blendMode(.destinationOut)
            Capsule()
            Text("\(badge)")
                .font(.system(size: 8, weight: .heavy))
                .padding(.horizontal, 2.5)
                .frame(minWidth: 10, minHeight: 10)
                .blendMode(.destinationOut)
        }
        .fixedSize()
    }
}
