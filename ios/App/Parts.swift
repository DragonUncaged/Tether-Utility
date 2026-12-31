import SwiftUI

/// One screen: where things stand, what belongs to it, and one big button below.
struct Page<Content: View, Action: View>: View {
    let headline: String
    @ViewBuilder let content: Content
    @ViewBuilder let action: Action

    var body: some View {
        NavigationStack {
            Form {
                Section {
                    Text(headline)
                        .font(.title.bold())
                        .accessibilityAddTraits(.isHeader)
                        .listRowBackground(Color.clear)
                }
                content
            }
            .scrollDismissesKeyboard(.immediately)
            .safeAreaInset(edge: .bottom, spacing: 0) { action }
            .navigationTitle("Tether Utility")
            .navigationBarTitleDisplayMode(.inline)
            // VoiceOver would not notice that the screen has moved on.
            .onChange(of: headline) { AccessibilityNotification.Announcement(headline).post() }
        }
    }
}

struct BigButton: View {
    let title: LocalizedStringKey
    var ends = false
    let action: () -> Void
    @Environment(\.isEnabled) private var isEnabled

    /// The accent colour is dark in the light theme and light in the dark one, and iOS
    /// would write white on both.
    private var textColor: Color {
        if !isEnabled { .secondary } else if ends { .white } else { Color(.systemBackground) }
    }

    var body: some View {
        Button(action: action) { Text(title).foregroundStyle(textColor).frame(maxWidth: .infinity) }
            .buttonStyle(.borderedProminent)
            .controlSize(.large)
            .tint(ends ? .red : nil)
            .padding()
            .background(.bar)
    }
}

struct Problem: View {
    let text: String

    var body: some View {
        Section { Label(text, systemImage: "exclamationmark.triangle").foregroundStyle(.red) }
    }
}

struct Waiting: View {
    var body: some View {
        Section { ProgressView().frame(maxWidth: .infinity).listRowBackground(Color.clear) }
    }
}

/// Shows what is typed, passwords too: somebody has to copy it from another screen.
struct Field: View {
    let title: LocalizedStringKey
    @Binding var text: String
    var keyboard = UIKeyboardType.default

    var body: some View {
        LabeledContent(title) {
            TextField(title, text: $text, prompt: Text(verbatim: ""))
                .multilineTextAlignment(.trailing)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .keyboardType(keyboard)
        }
    }
}

func dataUsed(_ bytes: Int64) -> String { bytes.formatted(.byteCount(style: .file, spellsOutZero: false)) }
