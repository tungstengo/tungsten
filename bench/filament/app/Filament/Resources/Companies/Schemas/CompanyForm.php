<?php

namespace App\Filament\Resources\Companies\Schemas;

use App\Filament\Resources\Companies\Tables\CompaniesTable;
use Filament\Forms\Components\FileUpload;
use Filament\Forms\Components\MarkdownEditor;
use Filament\Forms\Components\Radio;
use Filament\Forms\Components\Repeater;
use Filament\Forms\Components\RichEditor;
use Filament\Forms\Components\Select;
use Filament\Forms\Components\TagsInput;
use Filament\Forms\Components\TextInput;
use Filament\Forms\Components\Toggle;
use Filament\Schemas\Components\Section;
use Filament\Schemas\Components\Tabs;
use Filament\Schemas\Components\Tabs\Tab;
use Filament\Schemas\Components\Utilities\Get;
use Filament\Schemas\Schema;

// The same form as the Go demo's Companies form: four tabs, the same
// fields and rules.
class CompanyForm
{
    public static function configure(Schema $schema): Schema
    {
        $cities = array_combine(CompaniesTable::CITIES, CompaniesTable::CITIES);
        $phone = '/^\+\d{1,3} \d{1,2} \d{3} \d{4}$/';

        return $schema->columns(1)->components([
            Tabs::make()->tabs([
                Tab::make('General')->columns(2)->schema([
                    TextInput::make('name')->label('Company name')->required()->maxLength(160)->columnSpanFull(),
                    TextInput::make('slug')->label('Slug')->maxLength(180)->columnSpanFull(),
                    Select::make('category_id')->label('Category')->relationship('category', 'name')->searchable()->required(),
                    Select::make('city')->label('City')->options($cities)->default('London')->required(),
                    Toggle::make('published')->label('Published'),
                ]),
                Tab::make('Contact and media')->schema([
                    Section::make('Public details')->description("Shown on the company's public directory page.")->columns(2)->schema([
                        TextInput::make('phone')->label('Phone')->placeholder('+44 20 555 0142')->regex($phone)->required(),
                        Radio::make('price_level')->label('Price level')->options(['$' => '$', '$$' => '$$', '$$$' => '$$$']),
                        FileUpload::make('logo')->label('Logo')->image()->disk('public')->directory('logos')->maxSize(2048)->columnSpanFull(),
                        FileUpload::make('photos')->label('Photos')->image()->multiple()->maxFiles(8)->disk('public')->directory('photos')->maxSize(4096)->columnSpanFull(),
                    ]),
                    Section::make('Branches')->schema([
                        Repeater::make('branches')->label('Branches')->columns(2)->maxItems(10)->addActionLabel('Add branch')
                            ->itemLabel(fn (array $state) => $state['name'] ?? null)
                            ->schema([
                                TextInput::make('name')->label('Branch name')->required()->maxLength(80),
                                Select::make('city')->label('City')->options($cities)->required(),
                                TextInput::make('phone')->label('Phone')->regex($phone),
                                Toggle::make('sunday')->label('Open on Sundays'),
                            ]),
                    ]),
                ]),
                Tab::make('Service')->schema([
                    Section::make('Delivery and staff')->columns(3)->schema([
                        Toggle::make('delivery')->label('Delivery')->live(),
                        TextInput::make('delivery_km')->label('Delivery radius (km)')->numeric()->minValue(1)->maxValue(50)
                            ->required()->visible(fn (Get $get) => (bool) $get('delivery')),
                        TextInput::make('employees')->label('Employees')->numeric()->minValue(1)->maxValue(10000),
                    ]),
                    Section::make('Opening hours')->schema([
                        Repeater::make('hours')->label('Opening hours')->columns(2)->maxItems(7)->schema([
                            TextInput::make('key')->label('Day'),
                            TextInput::make('value')->label('Hours'),
                        ]),
                    ]),
                ]),
                Tab::make('Marketing')->schema([
                    Select::make('amenities')->label('Amenities')->relationship('amenities', 'name')->multiple()->preload(),
                    TagsInput::make('tags')->label('Tags')->separator(','),
                    MarkdownEditor::make('description')->label('Description')->maxLength(5000),
                    RichEditor::make('campaign')->label('Special offer')->maxLength(4000),
                ]),
            ]),
        ]);
    }
}
