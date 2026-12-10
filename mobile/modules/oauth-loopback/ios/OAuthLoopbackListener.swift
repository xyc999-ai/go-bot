import Network

enum OAuthLoopbackTransport {
  static func makeListener(port: UInt16, onConnection: @escaping (NWConnection) -> Void) throws -> NWListener {
    let parameters = NWParameters.tcp
    // NWListener already listens on both IP families. Two listeners for
    // localhost can contend for the same port even with different endpoints.
    // Restrict the single listener to lo0, including for numeric redirects.
    parameters.requiredInterfaceType = .loopback
    let listener = try NWListener(using: parameters, on: NWEndpoint.Port(rawValue: port)!)
    listener.newConnectionHandler = { connection in
      // Simulator may not enforce the interface constraint. Check the peer
      // before reading any HTTP request on every platform as well.
      guard isLoopback(connection.endpoint) else { connection.cancel(); return }
      onConnection(connection)
    }
    return listener
  }

  private static func isLoopback(_ endpoint: NWEndpoint) -> Bool {
    guard case .hostPort(let host, _) = endpoint else { return false }
    switch host {
    case .ipv4(let address): return address.rawValue.first == 127
    case .ipv6(let address):
      let bytes = Array(address.rawValue)
      return bytes == Array(repeating: UInt8(0), count: 15) + [1]
        || (Array(bytes.prefix(12)) == Array(repeating: UInt8(0), count: 10) + [255, 255] && bytes[12] == 127)
    default: return false
    }
  }
}
