<?php

namespace App\Filament\Resources\Companies\Tables;

use Filament\Actions\BulkActionGroup;
use Filament\Actions\DeleteBulkAction;
use Filament\Actions\EditAction;
use Filament\Tables\Columns\IconColumn;
use Filament\Tables\Columns\ImageColumn;
use Filament\Tables\Columns\Summarizers\Average;
use Filament\Tables\Columns\Summarizers\Sum;
use Filament\Tables\Columns\TextColumn;
use Filament\Tables\Columns\ToggleColumn;
use Filament\Tables\Filters\Filter;
use Filament\Tables\Filters\SelectFilter;
use Filament\Tables\Filters\TernaryFilter;
use Filament\Tables\Table;
use Filament\Forms\Components\DatePicker;
use Filament\Forms\Components\TextInput;
use Illuminate\Database\Eloquent\Builder;

// The same list as the Go demo's Companies table: columns, sorting,
// search, totals and filters.
class CompaniesTable
{
    public const CITIES = ['Amsterdam', 'Berlin', 'Lisbon', 'London', 'Madrid', 'Paris', 'Prague', 'Vienna'];

    public static function configure(Table $table): Table
    {
        return $table
            ->columns([
                ImageColumn::make('logo')->label('')->disk('public')->square(),
                TextColumn::make('name')->label('Company name')->sortable()->searchable(),
                TextColumn::make('category.name')->label('Category'),
                TextColumn::make('city')->label('City')->sortable()->searchable(),
                TextColumn::make('phone')->label('Phone'),
                ToggleColumn::make('published')->label('Published'),
                TextColumn::make('price_level')->label('Price')->toggleable(isToggledHiddenByDefault: true),
                TextColumn::make('employees')->label('Employees')->numeric()->sortable()
                    ->summarize([Sum::make(), Average::make()]),
                IconColumn::make('delivery')->label('Delivery')->boolean()->toggleable(isToggledHiddenByDefault: true),
                TextColumn::make('amenities.name')->label('Amenities')->badge()->limitList(2),
                TextColumn::make('tags')->label('Tags')->toggleable(isToggledHiddenByDefault: true),
                TextColumn::make('created_at')->label('Added')->since()->sortable(),
            ])
            ->defaultSort('created_at', 'desc')
            ->defaultPaginationPageOption(25)
            ->filters([
                SelectFilter::make('category_id')->label('Category')->relationship('category', 'name'),
                SelectFilter::make('city')->label('City')->options(array_combine(self::CITIES, self::CITIES)),
                TernaryFilter::make('published')->label('Status'),
                Filter::make('employees')->schema([
                    TextInput::make('min')->numeric(),
                    TextInput::make('max')->numeric(),
                ])->query(fn (Builder $query, array $data) => $query
                    ->when($data['min'] ?? null, fn ($q, $v) => $q->where('employees', '>=', $v))
                    ->when($data['max'] ?? null, fn ($q, $v) => $q->where('employees', '<=', $v))),
                Filter::make('created_at')->label('Added')->schema([
                    DatePicker::make('from'),
                    DatePicker::make('until'),
                ])->query(fn (Builder $query, array $data) => $query
                    ->when($data['from'] ?? null, fn ($q, $v) => $q->whereDate('created_at', '>=', $v))
                    ->when($data['until'] ?? null, fn ($q, $v) => $q->whereDate('created_at', '<=', $v))),
            ])
            ->recordActions([
                EditAction::make(),
            ])
            ->toolbarActions([
                BulkActionGroup::make([
                    DeleteBulkAction::make(),
                ]),
            ]);
    }
}
