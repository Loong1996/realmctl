#!/bin/sh
# Run with an existing locally built HopAxis binary. All controllers, Nodes,
# sessions and checkout fixtures are disposable. Ignore deployment credentials.
set -eu
cd "$(dirname "$0")/.."
binary=${1:-bin/hopaxis}
test -x "$binary" || { echo "请先运行 make build 或提供本机构建的程序路径" >&2; exit 2; }
for key in $(env | sed -n 's/^\(HOPAXIS_[a-zA-Z0-9_]*\)=.*/\1/p'); do unset "$key"; done
export PYTHONDONTWRITEBYTECODE=1

for name in ui modules console_wave group_paths batch batch_tasks ny_import admin_factor staff_ui commerce_extended portal_journey theme_packages \
    console_start console_settings storage_locations feature_switches node_settings host_settings theme_start theme_preview qinglan navigation bot_signin live_library \
    integration_languages v24_i18n v211_i18n step_assistant; do
    python3 "scripts/test_$name.py" --binary "$binary" --browser both
done
for name in service_selection exit_view large_lists i18n new_i18n wave_i18n next_i18n themes plan_periods status_i18n payments; do
    python3 "scripts/test_$name.py" --browser both
done
for engine in chromium webkit; do
    python3 scripts/test_primary_ip.py --browser "$engine"
    python3 scripts/test_gost_carriers.py --browser "$engine"
    python3 scripts/test_fxp_v3.py --browser "$engine"
    python3 scripts/test_plugin_runtime.py --binary "$binary" --browser "$engine"
    python3 scripts/test_observe_speed.py "$binary" --engine "$engine"
    python3 scripts/test_groups.py --binary "$binary" --browser "$engine"
    python3 scripts/test_dns_groups.py --browser "$engine"
    python3 scripts/test_theme_market.py --binary "$binary" --browser "$engine"
    python3 scripts/test_target_pools.py "$binary" --browser "$engine"
done
python3 -B scripts/openwrt_test.py
python3 scripts/test_ssh_console.py
python3 scripts/test_onboarding.py
python3 scripts/test_handoff_wizard.py
python3 scripts/test_nic_limits.py
python3 scripts/test_release_console.py --binary "$binary"
python3 scripts/test_route_columns.py
python3 scripts/test_notifications.py "$binary"
python3 scripts/test_notify_rules.py "$binary"
python3 internal/commerce/testdata/portal_home.py "$binary"
python3 internal/commerce/testdata/portal.py "$binary"
python3 internal/commerce/testdata/confirmation.py "$binary"
python3 internal/commerce/testdata/portal_views.py "$binary"
python3 internal/commerce/testdata/tickets.py "$binary"
node --test scripts/test_host_config.mjs internal/assistant/dashboard_test.mjs internal/dashboard/refresh_test.mjs scripts/test_install_controller_ca.mjs

# These suites need their own synthetic database and report fixtures.
HOPAXIS_TEST_TARGET_UI=1 HOPAXIS_TEST_MARKET_UI=1 HOPAXIS_TEST_BULLETIN_UI=1 \
HOPAXIS_TEST_ASSISTANT_UI=1 HOPAXIS_TEST_SELFSERVICE_UI=1 HOPAXIS_TEST_PANEL_CONNECTIONS=1 \
    go test -p 2 -count=1 -timeout=7m ./internal/control \
    -run '^Test(TargetPolicy|Market|Bulletin|SelfService|SelfSelection|AccountProduct|AccountPolicy|AssistantV24|AssistantManaged|PanelConnection)Browser$'
for engine in chromium webkit; do
    HOPAXIS_TEST_BBR_UI="$engine" HOPAXIS_TEST_INVENTORY_UI="$engine" \
    HOPAXIS_TEST_LEDGER_UI="$engine" go test -p 2 -count=1 -timeout=5m ./internal/control \
        -run '^Test(PluginBBR|CommerceInventory|PortalLedger)Browser$'
done
