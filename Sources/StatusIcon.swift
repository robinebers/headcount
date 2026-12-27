import SwiftUI

/// The menu bar icon: a Mac saying hello, with the number of high readings in it.
struct StatusIcon: View {
    let badge: Int

    private static let size: CGFloat = 17
    private static let dot: CGFloat = 11.4
    private static let wave: CGFloat = 2.7

    @MainActor static func image(badge: Int) -> NSImage? {
        let renderer = ImageRenderer(content: StatusIcon(badge: badge))
        renderer.scale = 2
        let image = renderer.nsImage
        image?.isTemplate = true
        image?.accessibilityDescription = badge == 0 ? "Sysmon" : "Sysmon, high readings: \(badge)"
        return image
    }

    var body: some View {
        ZStack(alignment: .bottomLeading) {
            Circle()
                .frame(width: Self.dot, height: Self.dot)
                .overlay {
                    if badge > 0 {
                        Text("\(badge)")
                            .font(.system(size: badge > 9 ? 7 : 8.5, weight: .heavy, design: .rounded))
                            .fixedSize()
                            .offset(x: 0.3) // The digits sit slightly left in their own space.
                            .blendMode(.destinationOut)
                    }
                }
            // A quarter circle around the middle of the dot.
            Path {
                $0.addArc(
                    center: CGPoint(x: Self.dot / 2, y: Self.size - Self.dot / 2),
                    radius: Self.size - (Self.dot + Self.wave) / 2,
                    startAngle: .degrees(-90), endAngle: .zero, clockwise: false
                )
            }
            .stroke(style: StrokeStyle(lineWidth: Self.wave, lineCap: .round))
        }
        .frame(width: Self.size, height: Self.size)
        .foregroundStyle(.black)
        .compositingGroup()
    }
}
