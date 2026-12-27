import SwiftUI

/// The menu bar icon: a Mac saying hello, with the number of high readings in it.
struct StatusIcon: View {
    let badge: Int

    private static let dot: CGFloat = 10.6
    private static let wave: CGFloat = 1.4
    private static let gap: CGFloat = 1
    private static let waves = [1, 0.65, 0.35]
    private static let size = dot + CGFloat(waves.count) * (wave + gap)

    @MainActor static func image(badge: Int) -> NSImage? {
        let renderer = ImageRenderer(content: StatusIcon(badge: badge))
        renderer.scale = 2
        let image = renderer.nsImage
        image?.isTemplate = true
        image?.accessibilityDescription = badge == 0 ? "Headcount" : "Headcount, high readings: \(badge)"
        return image
    }

    var body: some View {
        ZStack(alignment: .bottomLeading) {
            Circle()
                .frame(width: Self.dot, height: Self.dot)
                .overlay {
                    if badge > 0 {
                        Text("\(badge)")
                            .font(.system(size: badge > 9 ? 6.5 : 8, weight: .heavy, design: .rounded))
                            .fixedSize()
                            .offset(x: 0.3) // The digits sit slightly left in their own space.
                            .blendMode(.destinationOut)
                    }
                }
            ForEach(Array(Self.waves.enumerated()), id: \.offset) { index, opacity in
                // A quarter circle around the middle of the dot.
                Path {
                    $0.addArc(
                        center: CGPoint(x: Self.dot / 2, y: Self.size - Self.dot / 2),
                        radius: Self.dot / 2 + Self.gap + Self.wave / 2 + CGFloat(index) * (Self.wave + Self.gap),
                        startAngle: .degrees(-90), endAngle: .zero, clockwise: false
                    )
                }
                .stroke(style: StrokeStyle(lineWidth: Self.wave, lineCap: .round))
                .opacity(opacity)
            }
        }
        .frame(width: Self.size, height: Self.size)
        .foregroundStyle(.black)
        .compositingGroup()
    }
}
