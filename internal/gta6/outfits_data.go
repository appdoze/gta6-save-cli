package gta6

// Auto-generated from Save Garage v1.57.0 (NotHGM/save-garage, GPL-3.0): engine/outfitdata.py.
// Contains all 37 PS5-tested saved outfits (29 Lucia, 8 Jason) plus canonical slot tables.

type OutfitKitPair struct {
	Garment uint32 `json:"garment"`
	State   uint32 `json:"state"`
}

type SavedOutfitPreset struct {
	ID        string          `json:"id"`
	Character string          `json:"character"`
	Name      string          `json:"name"`
	PrefSlot  uint32          `json:"pref_slot"`
	Label     uint32          `json:"label"`
	Flag      int             `json:"flag"`
	PS5Tested bool            `json:"ps5_tested"`
	Kits      []OutfitKitPair `json:"kits"`
}

const (
	OutfitHiddenSlot uint32 = 0xa1205245 // Slot 6: hidden in PS5 wardrobe (Save Garage outfits.py HIDDEN)
	OutfitMaxListed  int    = 10         // PS5 shows at most 10 saved outfits per character
)

var allLookSlots = []uint32{
	0x1116fccb, 0x13cbed55, 0x1d58649e, 0x2750d0b2, 0x3db5f65a, 0x41e5e6b6, 0x44a72b72, 0x548503aa,
	0x563e915a, 0x5ced8cf1, 0x5f255430, 0x687cb981, 0x6d89bedc, 0x765d2dbe, 0x85cfe63f, 0x880274e1,
	0x89db5aec, 0x9c0b9d3b, 0x9d26590d, 0x9dc7a0b3, 0xa1205245, 0xa714bf1a, 0xb8a05664, 0xca6379ea,
	0xd7dcbfc1, 0xe251a9c6, 0xe2c176d8, 0xebb951c3, 0xfad4d047, 0xfd375f91, 0xfefd631d,
}

var savedOutfitSlotOrder = []uint32{
	0x563e915a, 0x6d89bedc, 0x880274e1, 0x9c0b9d3b, 0x9dc7a0b3, 0xa1205245, 0xb8a05664, 0xca6379ea, 0xe251a9c6, 0xfd375f91, 0xfefd631d,
}

var ps5TestedOutfits = []SavedOutfitPreset{
	{ID: "j-e251a9c6", Character: "jason", Name: "Nudist", PrefSlot: 0xe251a9c6, Label: 0xe4cdbfa1, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x5de8bb60, 0x44e21c90}}},
	{ID: "l-563e915a", Character: "lucia", Name: "Dirt Bike", PrefSlot: 0x563e915a, Label: 0xc0d82033, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xdbde4a3f, 0x9c783318}, {0x83cab552, 0x44e21c90}, {0x1b3f8f56, 0x44e21c90}, {0x57083a58, 0x44e21c90}, {0x18b2f3a2, 0x64fd3727}, {0xd047460f, 0x44e21c90}, {0x7e7b7381, 0x44e21c90}, {0xea8316ae, 0x44e21c90}}},
	{ID: "l-6d89bedc", Character: "lucia", Name: "Lingerie", PrefSlot: 0x6d89bedc, Label: 0xaa618487, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x3efa68a5, 0x44e21c90}, {0x270b4a67, 0x44e21c90}}},
	{ID: "l-880274e1", Character: "lucia", Name: "Stripper", PrefSlot: 0x880274e1, Label: 0xfb4c383c, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x5fbc5b9f, 0x44e21c90}, {0xf00d49e6, 0x44e21c90}, {0x5981b546, 0x44e21c90}, {0xfe941ccf, 0x44e21c90}, {0x11a1bdcf, 0x44e21c90}, {0x8f0f8625, 0x44e21c90}}},
	{ID: "l-9c0b9d3b", Character: "lucia", Name: "Diver", PrefSlot: 0x9c0b9d3b, Label: 0x819df5f2, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x74c5e395, 0x44e21c90}, {0x115b0a2f, 0x44e21c90}, {0x1f0413a1, 0x44e21c90}, {0xf7016e22, 0x44e21c90}, {0x6a1347bd, 0x44e21c90}, {0xf6d46238, 0x44e21c90}}},
	{ID: "l-9dc7a0b3", Character: "lucia", Name: "Jumpsuit", PrefSlot: 0x9dc7a0b3, Label: 0x30005f6d, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x4f4a1246, 0x44e21c90}, {0x245e8b26, 0x44e21c90}, {0x06acd848, 0x44e21c90}, {0xf402de5f, 0x44e21c90}, {0xdb6ffe03, 0x44e21c90}}},
	{ID: "l-a1205245", Character: "lucia", Name: "Coming Home", PrefSlot: 0xa1205245, Label: 0x97628e9f, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xf0ded209, 0x8b3a54bc}, {0xe99aead9, 0x44e21c90}, {0x024729fc, 0x44e21c90}, {0xe6c064f9, 0x44e21c90}, {0xdef65190, 0x44e21c90}}},
	{ID: "l-e251a9c6", Character: "lucia", Name: "Nudist", PrefSlot: 0xe251a9c6, Label: 0xe4cdbfa1, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xc0c41438, 0x44e21c90}, {0xcea5ad51, 0x44e21c90}}},
	{ID: "l-fd375f91", Character: "lucia", Name: "Nudist", PrefSlot: 0xfd375f91, Label: 0xe4cdbfa1, Flag: 1, PS5Tested: true, Kits: []OutfitKitPair{{0xc0c41438, 0x44e21c90}, {0xde83cfed, 0x44e21c90}}},
	{ID: "l-9c0b9d3b-ps5", Character: "lucia", Name: "Jumpsuit", PrefSlot: 0x9c0b9d3b, Label: 0x30005f6d, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xa1d959d6, 0x44e21c90}, {0x375af2f1, 0xdaff4881}, {0x29a5e8cb, 0x44e21c90}, {0xfc2ef652, 0x44e21c90}}},
	{ID: "l-9dc7a0b3-ps5", Character: "lucia", Name: "Mall Rats", PrefSlot: 0x9dc7a0b3, Label: 0x845ad609, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x4f4a1246, 0x44e21c90}, {0xc3705dc9, 0x44e21c90}, {0xdc09f658, 0x1e2f0834}, {0x77da5ffb, 0x44e21c90}, {0xcfec6b4a, 0x4c281f72}}},
	{ID: "l-b8a05664-ps5", Character: "lucia", Name: "The AudaCity", PrefSlot: 0xb8a05664, Label: 0x45a85dea, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x71f2afc0, 0x44e21c90}, {0xc3705dc9, 0x44e21c90}, {0xf6b9ab99, 0x44e21c90}, {0xf4f941c2, 0x1e2f0834}, {0xee156d7e, 0x4c281f72}}},
	{ID: "l-880274e1-ps5", Character: "lucia", Name: "Prologue", PrefSlot: 0x880274e1, Label: 0x62131f35, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x1e295c7a, 0x44e21c90}, {0xafbc682d, 0x44e21c90}, {0xaa4393dc, 0x44e21c90}, {0x82677fe6, 0x1e2f0834}, {0xf3566a4d, 0x44e21c90}, {0xeaba8bc0, 0xa03cdd16}, {0x2a47de63, 0x44e21c90}}},
	{ID: "l-6d89bedc-ps5", Character: "lucia", Name: "Prologue", PrefSlot: 0x6d89bedc, Label: 0x62131f35, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xeaba8bc0, 0x9ed83011}, {0x1e295c7a, 0x44e21c90}, {0xafbc682d, 0x44e21c90}, {0x82677fe6, 0x1e2f0834}, {0x2a47de63, 0x44e21c90}, {0x6f49ee5a, 0x44e21c90}}},
	{ID: "l-563e915a-ps5", Character: "lucia", Name: "Dealer's Choice", PrefSlot: 0x563e915a, Label: 0xd1e3e73e, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x7ed8f429, 0x9ed83011}, {0x9bd7726a, 0x44e21c90}, {0xdc09f658, 0x1e2f0834}, {0xb9691420, 0x44e21c90}, {0x080c9f97, 0x44e21c90}}},
	{ID: "l-ca6379ea-ps5", Character: "lucia", Name: "Operation Savage Glory", PrefSlot: 0xca6379ea, Label: 0x050f6e37, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xee156d7e, 0x44e21c90}, {0x07bac6e5, 0x44e21c90}, {0xaa9decef, 0x44e21c90}, {0xbad36614, 0x44e21c90}, {0xb9691420, 0x44e21c90}, {0x86094201, 0xf8a80346}, {0x572496a3, 0x44e21c90}, {0x46c38801, 0xc8619955}, {0x196f5a4f, 0x44e21c90}, {0x3de761db, 0x44e21c90}}},
	{ID: "l-e251a9c6-ps5", Character: "lucia", Name: "The Cartel Heist", PrefSlot: 0xe251a9c6, Label: 0xe9816d77, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xc3705dc9, 0x44e21c90}, {0xc92ee3d2, 0x44e21c90}, {0x17a43eea, 0x44e21c90}, {0x8d50e3b0, 0x44e21c90}, {0x796bab68, 0x44e21c90}, {0xaa9decef, 0x44e21c90}, {0x4c8626cc, 0x44e21c90}, {0xa2a8f72c, 0x44e21c90}, {0x2a7b538b, 0x44e21c90}, {0xe3f0b72f, 0x44e21c90}, {0x46c38801, 0xc8619955}}},
	{ID: "l-fd375f91-ps5", Character: "lucia", Name: "Bird in the Hand", PrefSlot: 0xfd375f91, Label: 0x5f04e6e1, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xa10f972c, 0x44e21c90}, {0x86094201, 0xf8a80346}, {0x07bac6e5, 0x44e21c90}, {0xaa9decef, 0x44e21c90}, {0xb9691420, 0x44e21c90}, {0xa6e45ac6, 0x44e21c90}, {0x572496a3, 0x44e21c90}, {0x5071bd4a, 0x44e21c90}, {0xdd9cf41b, 0x44e21c90}}},
	{ID: "j-6d89bedc-ps5", Character: "jason", Name: "The Cartel Heist", PrefSlot: 0x6d89bedc, Label: 0xe9816d77, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xdd10f442, 0xcf0f312f}, {0x8580b9d6, 0x44e21c90}, {0x3d087751, 0x44e21c90}, {0xcbab7572, 0xebfd59b5}, {0xe3570f00, 0x44e21c90}, {0x8459f6c8, 0x44e21c90}, {0x8f35d980, 0x44e21c90}, {0x659ceb3e, 0x44e21c90}, {0x82c4094b, 0x44e21c90}, {0xb03c9257, 0x44e21c90}, {0x12d3539a, 0x44e21c90}, {0xb0d52151, 0x44e21c90}, {0x3023c5cd, 0xc8619955}}},
	{ID: "j-880274e1-ps5", Character: "jason", Name: "VCIA Takedown", PrefSlot: 0x880274e1, Label: 0x37108ffc, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x1193fb76, 0x44e21c90}, {0xfafbe696, 0x44e21c90}, {0x2219dcc4, 0xc6aad2b1}, {0xb7c5501d, 0xe4c4982d}, {0x20f4d4a8, 0x44e21c90}, {0x6fa0a94b, 0x44e21c90}, {0x8580b9d6, 0x44e21c90}, {0xb0d52151, 0x44e21c90}}},
	{ID: "j-9c0b9d3b-ps5", Character: "jason", Name: "Jumpsuit", PrefSlot: 0x9c0b9d3b, Label: 0x30005f6d, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xa5d7a767, 0x44e21c90}, {0x32d06f51, 0x44e21c90}, {0xde72c037, 0x44e21c90}, {0xc81a2fcb, 0x44e21c90}, {0xa25eb6e9, 0x44e21c90}, {0x24c6eae6, 0x44e21c90}, {0xc7d1eb4a, 0x82f8d2cb}, {0x8d8a23fb, 0x44e21c90}}},
	{ID: "j-9dc7a0b3-ps5", Character: "jason", Name: "Operation Savage Glory", PrefSlot: 0x9dc7a0b3, Label: 0x050f6e37, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x8580b9d6, 0x44e21c90}, {0x404d9e19, 0x1465a09b}, {0x89174c8c, 0x44e21c90}, {0x82c4094b, 0x44e21c90}, {0x54c397b0, 0xfa6fcbe5}, {0xb0d52151, 0x44e21c90}, {0xa66d06e4, 0x1e2f0834}, {0x960ac1f8, 0x44e21c90}, {0x6b6e1203, 0x89d84801}, {0x975df912, 0xcf0f312f}}},
	{ID: "j-b8a05664-ps5", Character: "jason", Name: "Soldier", PrefSlot: 0xb8a05664, Label: 0x0ce5d246, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xa0fb660a, 0x44e21c90}, {0x984fa1ba, 0x44e21c90}, {0x09561c2f, 0x44e21c90}, {0x5eeafd66, 0xe5b8a1a9}, {0x0516a00e, 0xdd6cf7cc}, {0xc59565e5, 0x07b2e66b}, {0xfbe54587, 0x44e21c90}, {0x12ca5d27, 0x44e21c90}, {0x01258dab, 0x44e21c90}, {0x4117ed34, 0x44e21c90}, {0xe3305e00, 0x4c281f72}, {0x098e4f2d, 0x79928467}, {0xb83b6662, 0xb84fc004}, {0x01a3201b, 0x44e21c90}, {0xb03c9257, 0x44e21c90}, {0x9405db29, 0x44e21c90}, {0x3d44b98b, 0x44e21c90}, {0xd1ddd802, 0x44e21c90}, {0xcc274b6c, 0x44e21c90}}},
	{ID: "j-ca6379ea-ps5", Character: "jason", Name: "Police", PrefSlot: 0xca6379ea, Label: 0x6d7920f8, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x8580b9d6, 0x44e21c90}, {0x01f714f7, 0x1e2f0834}, {0x0ee1c578, 0x44e21c90}, {0x6ae6ac93, 0x44e21c90}, {0x24844eac, 0x07b2e66b}, {0x41096158, 0x44e21c90}, {0xb9cc5f2c, 0x44e21c90}, {0x5399c690, 0x44e21c90}, {0xde846765, 0x44e21c90}, {0xdd1de611, 0xcf0f312f}, {0x3023c5cd, 0xc8619955}, {0xdfef7e78, 0x44e21c90}, {0x3223f0b7, 0x44e21c90}, {0x2a46224c, 0x44e21c90}, {0x44977cef, 0x44e21c90}, {0xac6b0b9b, 0x1465a09b}}},
	{ID: "j-fd375f91-ps5", Character: "jason", Name: "Bird in the Hand", PrefSlot: 0xfd375f91, Label: 0x5f04e6e1, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x8580b9d6, 0x44e21c90}, {0x89174c8c, 0x44e21c90}, {0xb0d52151, 0x44e21c90}, {0x94cb20e2, 0x44e21c90}, {0x997b6a37, 0x44e21c90}, {0xa66d06e4, 0x1e2f0834}, {0x9e2ff786, 0x0d63ac6a}, {0x1b7ebd54, 0x44e21c90}, {0x3023c5cd, 0xc8619955}, {0x975df912, 0xcf0f312f}, {0x960ac1f8, 0x44e21c90}}},
	{ID: "l-day-release-ps5", Character: "lucia", Name: "Day Release", PrefSlot: 0x563e915a, Label: 0xa4f1724d, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x02b84ee7, 0x44e21c90}, {0xdc09f658, 0x1e2f0834}, {0xc3a087dc, 0x84ad9a62}, {0x6539db49, 0x44e21c90}, {0x4f4a1246, 0x44e21c90}, {0x437d969b, 0x44e21c90}, {0xa8077a54, 0x44e21c90}, {0x0e60a265, 0x44e21c90}, {0x6dc2d25e, 0xfb4bee45}, {0xc35391d3, 0xe4c4982d}, {0x14bc1f82, 0x44e21c90}, {0xc29e3993, 0x44e21c90}}},
	{ID: "l-vcia-attendant-ps5", Character: "lucia", Name: "VCIA Takedown", PrefSlot: 0x6d89bedc, Label: 0x37108ffc, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xebdc77de, 0x44e21c90}, {0xc1795585, 0x44e21c90}, {0x3573d0fe, 0x44e21c90}, {0x3c50c558, 0xacf61fa2}, {0x5ba8e45e, 0x44e21c90}, {0x7027e3e8, 0x44e21c90}, {0x5d171207, 0x44e21c90}, {0xcd4ec2e1, 0x44e21c90}, {0x09b38f1f, 0x44e21c90}, {0xaf0a0cf2, 0x88b2d58c}}},
	{ID: "l-vcia-hivis-ps5", Character: "lucia", Name: "VCIA Takedown", PrefSlot: 0x9c0b9d3b, Label: 0x37108ffc, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xc3705dc9, 0x44e21c90}, {0xee156d7e, 0x44e21c90}, {0x5aacbc83, 0x44e21c90}, {0x62aa5568, 0x44e21c90}, {0x0db6f9ed, 0x12340f82}, {0xaf0a0cf2, 0x09dc8f4e}}},
	{ID: "l-cooties-ps5", Character: "lucia", Name: "Cooties", PrefSlot: 0x9dc7a0b3, Label: 0xb5c5cbea, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x79c71a69, 0x44e21c90}, {0x3c1b1f99, 0x44e21c90}, {0x5d61ba5b, 0x44e21c90}, {0x4df03376, 0x44e21c90}, {0xc3a087dc, 0x84ad9a62}, {0x4f4a1246, 0x44e21c90}, {0x6539db49, 0x44e21c90}, {0x0e8a9c30, 0x44e21c90}, {0xba4d4518, 0x44e21c90}}},
	{ID: "l-get-the-chop-ps5", Character: "lucia", Name: "Get the Chop", PrefSlot: 0xb8a05664, Label: 0x55224cae, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x315c9c28, 0x44e21c90}, {0xa187dec1, 0x44e21c90}, {0xdc09f658, 0x1e2f0834}, {0xc3a087dc, 0x84ad9a62}, {0x6539db49, 0x44e21c90}, {0x5d8591e7, 0x44e21c90}, {0x4f4a1246, 0x44e21c90}, {0xb9691420, 0x44e21c90}, {0x5c1fa708, 0x44e21c90}}},
	{ID: "l-police-ps5", Character: "lucia", Name: "Police", PrefSlot: 0xca6379ea, Label: 0x6d7920f8, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xc3705dc9, 0x44e21c90}, {0xe91b96f1, 0x44e21c90}, {0xccffceef, 0x44e21c90}, {0xe5783f10, 0x1e2f0834}, {0x4336720c, 0x44e21c90}, {0xa7f9a1af, 0x44e21c90}, {0x0ce3804e, 0xf8a80346}, {0xa90dd138, 0x44e21c90}, {0xb66db61e, 0x44e21c90}, {0x46c38801, 0xc8619955}}},
	{ID: "l-dirt-bike-ps5", Character: "lucia", Name: "Dirt Bike", PrefSlot: 0xfd375f91, Label: 0xc0d82033, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x6539db49, 0x44e21c90}, {0x05040263, 0x788c69c1}, {0x431ebb22, 0x44e21c90}, {0xee156d7e, 0x4c281f72}, {0x6680f06e, 0x44e21c90}, {0xbc6fec64, 0x44e21c90}, {0x6deb7b70, 0x1e2f0834}, {0x18cd978d, 0x44e21c90}, {0xc3a087dc, 0x69b66474}}},
	{ID: "l-hidden-charges-ps5", Character: "lucia", Name: "Hidden Charges", PrefSlot: 0x563e915a, Label: 0x373641d7, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xc3705dc9, 0x44e21c90}, {0xa9de4911, 0x44e21c90}, {0x111eb5c6, 0x44e21c90}}},
	{ID: "l-vcia-cream-ps5", Character: "lucia", Name: "VCIA Takedown", PrefSlot: 0x6d89bedc, Label: 0x37108ffc, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x0ae2597b, 0x44e21c90}, {0xc1795585, 0x44e21c90}, {0x88c9200b, 0x44e21c90}, {0x11a61c28, 0x44e21c90}, {0xa562360d, 0x44e21c90}, {0x9b8c3c63, 0x44e21c90}, {0xcd4ec2e1, 0x44e21c90}, {0x09b38f1f, 0x44e21c90}, {0xaf0a0cf2, 0xdbae842c}}},
	{ID: "l-bunny-pyjamas-game", Character: "lucia", Name: "Overnight Charges", PrefSlot: 0xe251a9c6, Label: 0xe5de4b4d, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x6539db49, 0x44e21c90}, {0x4f4a1246, 0x44e21c90}, {0xeb09bc87, 0x44e21c90}, {0x12510f45, 0x44e21c90}, {0x0db60faf, 0x44e21c90}}},
	{ID: "l-ch1-blue-crop-jeans-game", Character: "lucia", Name: "Coming Home", PrefSlot: 0x9c0b9d3b, Label: 0x97628e9f, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0x843b3916, 0x44e21c90}, {0xc616dc84, 0x44e21c90}, {0x6539db49, 0x44e21c90}, {0xc3a087dc, 0x84ad9a62}, {0x936336fd, 0x44e21c90}, {0x0e60a265, 0x44e21c90}}},
	{ID: "l-ch1-blue-crop-shorts-game", Character: "lucia", Name: "Coming Home", PrefSlot: 0x9dc7a0b3, Label: 0x97628e9f, Flag: 0, PS5Tested: true, Kits: []OutfitKitPair{{0xc3a087dc, 0x84ad9a62}, {0x4f4a1246, 0x44e21c90}, {0x6539db49, 0x44e21c90}, {0x843b3916, 0x44e21c90}, {0xf92ec956, 0x44e21c90}, {0xc616dc84, 0x44e21c90}, {0x936336fd, 0x44e21c90}}},
}
