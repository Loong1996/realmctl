<?php
// Example config/realmctl.php in a trusted Laravel backend.
return [
    'origin' => env('REALMCTL_ORIGIN', 'http://127.0.0.1:8687'),
    'ca' => env('REALMCTL_CA_FILE'),
    'key' => env('REALMCTL_APP_KEY'),
    'webhook' => env('REALMCTL_WEBHOOK_SECRET'),
];
