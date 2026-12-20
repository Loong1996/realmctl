<?php
declare(strict_types=1);

use Realmctl\Client;
use Realmctl\PathService;
use Realmctl\LaravelServiceProvider;
use Illuminate\Container\Container;
use Illuminate\Contracts\Config\Repository;

require_once __DIR__ . '/../../../../sdk/php/Client.php';
require_once __DIR__ . '/../../../../sdk/php/PathService.php';

function check(bool $ok): void
{
    if (!$ok) {
        throw new RuntimeException('Unexpected PHP fixture response');
    }
}

function finish(PathService $service, string $id): array
{
    for ($i=0; $i<160; $i++) {
        $row = $service->status($id);
        if (!in_array($row['status'], ['approved', 'executing'], true)) {
            check($row['status'] === 'success');
            return $row;
        }
        usleep(50000);
    }
    throw new RuntimeException('queue did not drain');
}

$origin = getenv('RSDK_ORIGIN');
check(parse_url($origin, PHP_URL_HOST) === '127.0.0.1');
$api = new Client(getenv('RSDK_KEY'), $origin, getenv('RSDK_CA'));
$service = new PathService($api);
if ($autoload = getenv('REALMCTL_TEST_ILLUMINATE')) {
    require_once $autoload;
    require_once __DIR__ . '/../../../../sdk/php/LaravelServiceProvider.php';
    $container = new Container();
    $config = ['origin' => $origin, 'ca' => getenv('RSDK_CA'), 'key' => getenv('RSDK_KEY')];
    $container->instance(Repository::class, new \Illuminate\Config\Repository(['realmctl' => $config]));
    (new LaravelServiceProvider($container))->register();
    $api = $container->make(Client::class);
    check($container->make(Client::class) === $api);
    $service = $container->make(PathService::class);
    $container->forgetScopedInstances();
    check($container->make(Client::class) !== $api);
}
check(in_array('paths', $api->capabilities()['features'], true));
check($api->page('servers', 0, 1)['has_more']);
check($api->server('local')['business']['addresses'][0]['id'] === 'main');
check($api->permissions('local')['can_create']);
check($api->usage()['max_paths'] === 50);
check($api->ports('local')['reserved'][0]['start'] === 20006);
check($api->checkPorts('local', ['ports'=>[20004], 'listen_addr'=>'0.0.0.0', 'tcp'=>true])['items'][0]['available']);
$fixture = json_decode(getenv('RSDK_SIGNATURE'), true, 32, JSON_THROW_ON_ERROR);
$body = base64_decode($fixture['raw'], true);
$verify = fn(string $data) => Client::verifyDelivery($fixture['secret'], $fixture['id'], $fixture['timestamp'], $fixture['signature'], $data);
check($verify($body)['id'] === $fixture['id']);
try {
    $verify($body . "\n");
    throw new RuntimeException('changed event was accepted');
} catch (InvalidArgumentException) {
}
$intent = PathService::twoHop([
    ['name'=>'HK-PHP-1', 'server_id'=>'local', 'address_id'=>'main', 'port'=>20003, 'external_id'=>'php-1'],
    ['name'=>'HK-PHP-2', 'server_id'=>'local', 'address_id'=>'main', 'port'=>20004, 'external_id'=>'php-2'],
], getenv('RSDK_RELAY'), 'inside', 30003, '192.0.2.6', 443, 'HK');
$bundle = $service->prepare($intent);
check(!$bundle['review'] && $bundle['preview']['data']['actions'] === 3);
$first = $service->submit($bundle);
$saved = finish($service, $first['operation_id']);
check($service->submit($bundle)['duplicate']);
check($api->page('paths')['total'] === 2);
$ids = $saved['path_ids'];
check($api->check($ids)['queued']);
check($api->path($ids[0])['client_host'] === 'edge.example.org');
check($api->health($ids[0])['path_id'] === $ids[0]);
check($api->page('events')['stream_id'] !== '');
$remove = ['paths'=>array_map(fn($id) => ['action'=>'delete','id'=>$id],$ids)];
$pending = $service->submit($service->prepare($remove, true));
check($pending['status'] === 'pending');
$detail = $api->proposal($pending['id']);
check($api->cancel($pending['id'], $detail['etag'])['status'] === 'cancelled');
$end = $service->submit($service->prepare($remove));
finish($service, $end['operation_id']);
check($api->page('paths')['total'] === 0);
