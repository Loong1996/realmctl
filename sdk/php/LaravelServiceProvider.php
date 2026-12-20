<?php
declare(strict_types=1);

namespace Realmctl;

use Illuminate\Contracts\Config\Repository;
use Illuminate\Support\ServiceProvider;

/** Register this provider after adding Realmctl\ to the backend autoloader. */
final class LaravelServiceProvider extends ServiceProvider
{
    public function register(): void
    {
        $this->app->scoped(Client::class, static function ($app): Client {
            $config = $app->make(Repository::class);
            return new Client(
                $config->get('realmctl.key'),
                $config->get('realmctl.origin'),
                $config->get('realmctl.ca'),
            );
        });
    }
}
