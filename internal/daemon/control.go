package daemon

import "realmctl/internal/model"

// ControlListen is the local API used by the CLI and by the panel.
// The public panel is a separate process and is not started here.
const ControlListen = model.ControlListen
