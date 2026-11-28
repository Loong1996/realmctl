package daemon

// ControlListen is the local API used by the CLI and by the panel.
// The public panel is a separate process and is not started here.
const ControlListen = "127.0.0.1:8687"
