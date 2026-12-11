<?php

namespace App\Filament\Resources\Companies\Pages;

use App\Filament\Resources\Companies\CompanyResource;
use App\Models\Company;
use Filament\Actions\CreateAction;
use Filament\Resources\Pages\ListRecords;
use Filament\Schemas\Components\Tabs\Tab;
use Illuminate\Database\Eloquent\Builder;

class ListCompanies extends ListRecords
{
    protected static string $resource = CompanyResource::class;

    protected function getHeaderActions(): array
    {
        return [
            CreateAction::make(),
        ];
    }

    // The same tabs, with counts, as the Go demo's list.
    public function getTabs(): array
    {
        $tabs = [
            'all' => fn (Builder $query) => $query,
            'published' => fn (Builder $query) => $query->where('published', true),
            'drafts' => fn (Builder $query) => $query->where('published', false),
            'delivery' => fn (Builder $query) => $query->where('delivery', true),
            'no logo' => fn (Builder $query) => $query->whereNull('logo'),
        ];

        $out = [];
        foreach ($tabs as $name => $scope) {
            $out[$name] = Tab::make(ucfirst($name))
                ->modifyQueryUsing($scope)
                ->badge(fn () => $scope(Company::query())->count());
        }

        return $out;
    }
}
