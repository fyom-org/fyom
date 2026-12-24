import Foundation
import Network

/// Discovers _fyom._tcp through Network.framework. Using Bonjour rather
/// than raw UDP sockets avoids the separately approved multicast
/// entitlement and lets iOS present its Local Network permission prompt.
final class FyomDiscoveryPlugin: MyGoPlugin {
    private var browser: NWBrowser?
    private var connections: [NWConnection] = []
    private var resolving: Set<String> = []
    private var results: [String: Candidate] = [:]
    private var generation = 0

    private struct Candidate {
        var id: String
        var name: String
        var addresses: Set<String>
    }

    func call(_ method: String, _ args: [String: Any], _ reply: @escaping PluginReply) {
        switch method {
        case "acquire":
            // The browse below triggers the Local Network prompt. Keep a
            // no-op success here so the Go API stays uniform with Android.
            reply(.success(nil))
        case "browse":
            let timeout = (args["timeout"] as? Double) ?? 4.0
            browse(timeout: timeout, reply: reply)
        case "release":
            stop()
            reply(.success(nil))
        default:
            reply(.failure(PluginFailure("NoMethod", method)))
        }
    }

    private func browse(timeout: Double, reply: @escaping PluginReply) {
        stop()
        results.removeAll()
        resolving.removeAll()
        generation += 1
        let myGeneration = generation
        var finished = false

        let parameters = NWParameters()
        parameters.includePeerToPeer = false
        let browser = NWBrowser(
            for: .bonjourWithTXTRecord(type: "_fyom._tcp", domain: "local."),
            using: parameters
        )
        self.browser = browser
        var answered = false
        var stateError: Error?

        func finish() {
            guard !answered, myGeneration == generation else { return }
            // Give in-flight endpoint resolutions a short grace period;
            // otherwise a service seen just before the deadline would be
            // dropped with no address.
            if !connections.isEmpty && !finished {
                finished = true
                DispatchQueue.main.asyncAfter(deadline: .now() + 0.35) {
                    finish()
                }
                return
            }
            if results.values.allSatisfy({ $0.addresses.isEmpty }), let error = stateError {
                answered = true
                reply(.failure(PluginFailure("LocalNetwork", error.localizedDescription)))
                stop()
                return
            }
            answered = true
            let candidates = results.values
                .filter { !$0.addresses.isEmpty }
                .map { candidate -> [String: Any] in
                    [
                        "id": candidate.id,
                        "name": candidate.name,
                        "addresses": Array(candidate.addresses).sorted(),
                    ]
                }
            reply(.success(["candidates": candidates]))
            stop()
        }

        browser.browseResultsChangedHandler = { [weak self] changes, _ in
            guard let self, myGeneration == self.generation else { return }
            for change in changes {
                switch change {
                case .added(let result), .changed(old: _, new: let result, flags: _):
                    self.consume(result)
                case .removed(let result):
                    self.results.removeValue(forKey: self.key(for: result))
                default:
                    break
                }
            }
        }
        browser.stateUpdateHandler = { [weak self] state in
            guard let self, myGeneration == self.generation else { return }
            switch state {
            case .failed(let error):
                stateError = error
                if self?.results.isEmpty == true {
                    finish()
                }
            case .waiting(let error):
                // The first local-network operation may be denied while
                // the system prompt is still undetermined. Keep the
                // browser alive until the user answers; the timeout
                // below reports this error if no candidates arrived.
                stateError = error
            default:
                break
            }
        }
        browser.start(queue: .main)
        DispatchQueue.main.asyncAfter(deadline: .now() + max(0.1, timeout)) {
            finish()
        }
    }

    private func consume(_ result: NWBrowser.Result) {
        let key = key(for: result)
        var id = key
        var name = ""
        if case .bonjour(let record) = result.metadata {
            let txt = record.dictionary
            if let value = txt["id"], !value.isEmpty {
                id = value
            }
            if let value = txt["name"] {
                name = value
            }
        }

        var candidate = results[key] ?? Candidate(id: id, name: name, addresses: [])
        candidate.id = id
        candidate.name = name
        results[key] = candidate

        let resolutionKey = key + "|" + result.endpoint.debugDescription
        guard !resolving.contains(resolutionKey) else { return }
        resolving.insert(resolutionKey)
        resolve(result.endpoint, key: key)
    }

    /// NWBrowser yields Bonjour service endpoints. A short-lived
    /// NWConnection resolves one to the host/port pair Go can use.
    private func resolve(_ endpoint: NWEndpoint, key: String) {
        let parameters = NWParameters.tcp
        parameters.includePeerToPeer = false
        let connection = NWConnection(to: endpoint, using: parameters)
        connections.append(connection)
        let myGeneration = generation
        connection.stateUpdateHandler = { [weak self] state in
            guard let self, myGeneration == self.generation else { return }
            switch state {
            case .ready:
                if let path = connection.currentPath,
                   case .hostPort(let host, let port) = path.remoteEndpoint,
                   let address = self?.address(host: host, port: port)
                {
                    if var candidate = self?.results[key] {
                        candidate.addresses.insert(address)
                        self?.results[key] = candidate
                    }
                }
                self?.finishResolution(connection)
            case .failed, .cancelled:
                self?.finishResolution(connection)
            default:
                break
            }
        }
        connection.start(queue: .main)
    }

    private func finishResolution(_ connection: NWConnection) {
        connection.cancel()
        if let index = connections.firstIndex(where: { $0 === connection }) {
            connections.remove(at: index)
        }
    }

    private func address(host: NWEndpoint.Host, port: NWEndpoint.Port) -> String? {
        let value: String
        switch host {
        case .ipv4(let address):
            value = "\(address)"
        case .ipv6(let address):
            value = "[\(address)]"
        case .name(let name, _):
            value = name
        @unknown default:
            value = "\(host)"
        }
        guard !value.isEmpty else { return nil }
        return "http://\(value):\(port.rawValue)"
    }

    private func key(for result: NWBrowser.Result) -> String {
        switch result.endpoint {
        case .service(let name, _, _, _):
            return name
        default:
            return result.endpoint.debugDescription
        }
    }

    private func stop() {
        generation += 1
        browser?.cancel()
        browser = nil
        for connection in connections {
            connection.cancel()
        }
        connections.removeAll()
    }
}