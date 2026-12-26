// A small app to try the simulator tests with, when there is no app to test: it asks the field for its matches every
// second and says whether the field answers. It is not shipped.

import SwiftUI

@main
struct ProbeApp: App {
    @StateObject private var field = Field()

    var body: some Scene {
        WindowGroup {
            TabView {
                StatusScreen().tabItem { Label("Status", systemImage: "antenna.radiowaves.left.and.right") }
                MatchesScreen().tabItem { Label("Matches", systemImage: "list.bullet") }
            }
            .environmentObject(field)
            .task { await field.follow() }
        }
    }
}

struct Match: Decodable, Identifiable {
    let Id: Int
    let ShortName: String
    let Red1: Int
    let Blue1: Int
    var id: Int { Id }
}

@MainActor
final class Field: ObservableObject {
    @Published var address = "http://127.0.0.1:8080"
    @Published var matches: [Match] = []
    @Published var connected = false

    func follow() async {
        while !Task.isCancelled {
            do {
                guard let url = URL(string: address + "/api/matches/qualification") else { throw URLError(.badURL) }
                let (data, _) = try await URLSession.shared.data(for: URLRequest(url: url, timeoutInterval: 2))
                matches = try JSONDecoder().decode([Match].self, from: data)
                connected = true
            } catch {
                connected = false
            }
            try? await Task.sleep(for: .seconds(1))
        }
    }
}

struct StatusScreen: View {
    @EnvironmentObject private var field: Field
    @State private var typed = "http://127.0.0.1:8080"

    var body: some View {
        NavigationStack {
            Form {
                Section("Field") {
                    Text(field.connected ? "Connected" : "No connection to the field")
                        .foregroundStyle(field.connected ? .green : .red)
                }
                Section("Address") {
                    TextField("Field address", text: $typed)
                        .textInputAutocapitalization(.never)
                        .autocorrectionDisabled()
                        .accessibilityIdentifier("address")
                    Button("Use this address") { field.address = typed }
                }
            }
            .navigationTitle("Probe")
        }
    }
}

struct MatchesScreen: View {
    @EnvironmentObject private var field: Field

    var body: some View {
        NavigationStack {
            List(field.matches) { match in
                NavigationLink(match.ShortName) {
                    Text("\(match.ShortName): \(match.Red1) against \(match.Blue1)").navigationTitle(match.ShortName)
                }
            }
            .navigationTitle("Matches")
        }
    }
}
