import SwiftUI

/// The licences of the engine in the app. ios/engine/build.sh checks licences.txt.
struct LicencesView: View {
    private let paragraphs: [String] = {
        let file = Bundle.main.url(forResource: "licences", withExtension: "txt")
        let text = file.flatMap { try? String(contentsOf: $0, encoding: .utf8) } ?? ""
        return text.components(separatedBy: "\n\n").map { $0.trimmingCharacters(in: .newlines) }.filter { !$0.isEmpty }
    }()

    var body: some View {
        ScrollView {
            LazyVStack(alignment: .leading, spacing: 8) {
                ForEach(paragraphs.indices, id: \.self) { Text(verbatim: paragraphs[$0]).font(.footnote) }
            }
            .padding()
        }
        .navigationTitle("Licences")
    }
}
