// Run from the repository root with swift scripts/mac-icon.swift.
// Package the shared leaf artwork on the macOS icon grid. The source
// includes a transparent surround which varies slightly on each edge.
import AppKit

let root = URL(fileURLWithPath: FileManager.default.currentDirectoryPath)
let source = try Data(contentsOf: root.appendingPathComponent("app/resources/icon.png"))
guard let png = NSBitmapImageRep(data: source), png.pixelsWide == 1024,
      png.pixelsHigh == 1024,
      let tile = png.cgImage?.cropping(to: CGRect(x: 70, y: 72, width: 884, height: 884))
else { fatalError("Check the Grove source icon bounds") }

let files = FileManager.default
let set = files.temporaryDirectory.appendingPathComponent(UUID().uuidString + ".iconset")
try files.createDirectory(at: set, withIntermediateDirectories: false)
defer { try? files.removeItem(at: set) }

for points in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let pixels = points * scale
        let bitmap = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: pixels, pixelsHigh: pixels,
            bitsPerSample: 8, samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
            colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
        let canvas = NSGraphicsContext(bitmapImageRep: bitmap)!.cgContext
        let side = CGFloat(pixels)
        canvas.clear(CGRect(x: 0, y: 0, width: side, height: side))
        canvas.scaleBy(x: side / 1024, y: side / 1024)
        let grid = CGRect(x: 100, y: 100, width: 824, height: 824)
        canvas.addPath(CGPath(roundedRect: grid, cornerWidth: 178, cornerHeight: 178, transform: nil))
        canvas.clip()
        canvas.interpolationQuality = .high
        canvas.draw(tile, in: grid)
        let suffix = scale == 2 ? "@2x" : ""
        let path = set.appendingPathComponent("icon_\(points)x\(points)\(suffix).png")
        try bitmap.representation(using: .png, properties: [:])!.write(to: path)
    }
}
let pack = Process()
pack.executableURL = URL(fileURLWithPath: "/usr/bin/iconutil")
pack.arguments = ["-c", "icns", set.path, "-o", root.appendingPathComponent("app/Grove.icns").path]
try pack.run()
pack.waitUntilExit()
exit(pack.terminationStatus)
