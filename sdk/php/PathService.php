<?php
declare(strict_types=1);

namespace Realmctl;

use InvalidArgumentException;

/** Use a trusted server-side template. Do not pass a browser request through. */
final class PathService
{
    public function __construct(private readonly Client $client) {}

    /** Build a set of entries sharing one IX listener and landing. */
    public static function twoHop(array $entries, string $relayId, string $relayAddressId,
        int $relayPort, string $targetHost, int $targetPort, string $group): array
    {
        if (!$entries || count($entries) > 50) {
            throw new InvalidArgumentException('Expected 1 to 50 entries');
        }
        $paths = [];
        foreach ($entries as $entry) {
            $paths[] = [
                'action' => 'create',
                'path' => [
                    'name' => $entry['name'],
                    'group' => $group,
                    'priority' => $entry['priority'] ?? 10,
                    'external_id' => $entry['external_id'],
                    'client_address_id' => $entry['address_id'],
                    'tcp' => true, 'udp' => true, 'enabled' => true,
                    'hops' => [
                        ['server_id' => $entry['server_id'], 'listen_addr' => '0.0.0.0', 'listen_port' => $entry['port']],
                        ['server_id' => $relayId, 'address_id' => $relayAddressId, 'listen_addr' => '0.0.0.0', 'listen_port' => $relayPort],
                    ],
                    'target_host' => $targetHost,
                    'target_port' => $targetPort,
                ],
            ];
        }
        return ['paths' => $paths];
    }

    /** Save this bundle in the application's database before dispatching a job. */
    public function prepare(array $intent, bool $alwaysReview = false): array
    {
        $preview = $this->client->preview($intent);
        $review = $alwaysReview || $preview['data']['requires_approval'];
        return ['intent' => $intent, 'preview' => $preview, 'review' => $review, 'key' => bin2hex(random_bytes(24))];
    }

    /** Only accept the persisted original bundle, never a client-supplied approval. */
    public function submit(array $saved): array
    {
        return $this->client->submit($saved['intent'], $saved['preview'], $saved['key'], $saved['review']);
    }

    public function status(string $operationId): array
    {
        return $this->client->operation($operationId);
    }
}
