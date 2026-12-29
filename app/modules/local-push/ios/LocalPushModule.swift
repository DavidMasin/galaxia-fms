import ExpoModulesCore

struct LocalPushSettings: Record {
  @Field var mark = ""
  @Field var wifi: [String] = []
  @Field var host = ""
  @Field var certificate = ""
  @Field var token = ""
  @Field var titles: [String: String] = [:]
  @Field var text = ""
}

public final class LocalPushModule: Module {
  public func definition() -> ModuleDefinition {
    Name("LocalPush")

    AsyncFunction("configure") { (settings: LocalPushSettings) async throws in
      try await FieldWifi().listen(on: settings.wifi, token: settings.token, settings: [
        "mark": settings.mark, "host": settings.host, "certificate": settings.certificate, "titles": settings.titles,
        "text": settings.text,
      ])
    }

    AsyncFunction("mark") { () async throws -> String in
      try await FieldWifi().settings()?["mark"] as? String ?? ""
    }

    AsyncFunction("clear") { () async throws in
      try await FieldWifi().stop()
    }
  }
}
