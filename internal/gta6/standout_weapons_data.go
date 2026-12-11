package gta6

// Auto-generated from Save Garage v1.57.0 (NotHGM/save-garage, GPL-3.0): engine/weaponawards.py.
// 66 standout/reward/story weapon kits (kit hash -> award id, base gun hash, kit slot hash).

type StandoutWeaponSpec struct {
	KitHash   uint32 `json:"kit_hash"`
	AwardHash uint32 `json:"award_hash"`
	GunHash   uint32 `json:"gun_hash"`
	SlotHash  uint32 `json:"slot_hash"`
	Name      string `json:"name"`
	GunName   string `json:"gun_name"`
	Story     bool   `json:"story,omitempty"`
}

var allStandoutWeapons = []StandoutWeaponSpec{
	{KitHash: 0x00e292b5, AwardHash: 0xa028f2bb, GunHash: 0x298d4e30, SlotHash: 0x57d30765, Name: "0x00e292b5", GunName: "0x298d4e30", Story: false},
	{KitHash: 0x017f9fed, AwardHash: 0x8d8d87fd, GunHash: 0x63701876, SlotHash: 0x5ea59a44, Name: "0x017f9fed", GunName: "0x63701876", Story: false},
	{KitHash: 0x0cb1ac53, AwardHash: 0x37451509, GunHash: 0x5694b416, SlotHash: 0xcc276ee2, Name: "0x0cb1ac53", GunName: "0x5694b416", Story: false},
	{KitHash: 0x0eb9aede, AwardHash: 0xc82204a0, GunHash: 0x58a6daa2, SlotHash: 0x7e3a4ebe, Name: "0x0eb9aede", GunName: "0x58a6daa2", Story: false},
	{KitHash: 0x11a1b24a, AwardHash: 0x46f4f5ae, GunHash: 0x3a7f4de1, SlotHash: 0xf21bd861, Name: "0x11a1b24a", GunName: "0x3a7f4de1", Story: false},
	{KitHash: 0x1eac0ce3, AwardHash: 0x823a7f4a, GunHash: 0x73c0e6bd, SlotHash: 0x04603bfb, Name: "0x1eac0ce3", GunName: "0x73c0e6bd", Story: false},
	{KitHash: 0x24708d4a, AwardHash: 0xb5454554, GunHash: 0xb0942fb7, SlotHash: 0x27608c92, Name: "0x24708d4a", GunName: "0xb0942fb7", Story: false},
	{KitHash: 0x2734929a, AwardHash: 0xd9b93412, GunHash: 0x5ea6e528, SlotHash: 0x7fd4b26a, Name: "0x2734929a", GunName: "0x5ea6e528", Story: false},
	{KitHash: 0x2f1c94e7, AwardHash: 0xbb18986f, GunHash: 0x298d4e30, SlotHash: 0x57d30765, Name: "0x2f1c94e7", GunName: "0x298d4e30", Story: false},
	{KitHash: 0x38065d83, AwardHash: 0xecec3bff, GunHash: 0x241c85a2, SlotHash: 0xfe5d2084, Name: "0x38065d83", GunName: "0x241c85a2", Story: false},
	{KitHash: 0x4b76ed28, AwardHash: 0x63acaf92, GunHash: 0xa0f6d6a7, SlotHash: 0xf9c2df2e, Name: "0x4b76ed28", GunName: "0xa0f6d6a7", Story: false},
	{KitHash: 0x4b9fc780, AwardHash: 0x8517dc7f, GunHash: 0xa96d4140, SlotHash: 0x2522b031, Name: "0x4b9fc780", GunName: "0xa96d4140", Story: false},
	{KitHash: 0x4e1ccd51, AwardHash: 0x5dbc4cb4, GunHash: 0x5875b5dc, SlotHash: 0xbe0ca251, Name: "0x4e1ccd51", GunName: "0x5875b5dc", Story: false},
	{KitHash: 0x51d3a2e9, AwardHash: 0x1a25d025, GunHash: 0x29eb8ae0, SlotHash: 0xe21f83c8, Name: "0x51d3a2e9", GunName: "0x29eb8ae0", Story: false},
	{KitHash: 0x555e2464, AwardHash: 0x5c9f6cd5, GunHash: 0x241c85a2, SlotHash: 0xfe5d2084, Name: "0x555e2464", GunName: "0x241c85a2", Story: false},
	{KitHash: 0x56d31b70, AwardHash: 0x6286f90c, GunHash: 0x63900e61, SlotHash: 0x31f89f84, Name: "0x56d31b70", GunName: "0x63900e61", Story: false},
	{KitHash: 0x5a297b68, AwardHash: 0x39185bf2, GunHash: 0x63701876, SlotHash: 0x5ea59a44, Name: "0x5a297b68", GunName: "0x63701876", Story: false},
	{KitHash: 0x5e50e4e2, AwardHash: 0x6bfa83d6, GunHash: 0x77080f3e, SlotHash: 0x6afffcd6, Name: "0x5e50e4e2", GunName: "0x77080f3e", Story: false},
	{KitHash: 0x60daf863, AwardHash: 0xed4d7cd8, GunHash: 0x298d4e30, SlotHash: 0x57d30765, Name: "0x60daf863", GunName: "0x298d4e30", Story: false},
	{KitHash: 0x62dd0d81, AwardHash: 0x300d4284, GunHash: 0x298d4e30, SlotHash: 0x57d30765, Name: "0x62dd0d81", GunName: "0x298d4e30", Story: false},
	{KitHash: 0x639ca278, AwardHash: 0x4b57cf56, GunHash: 0x13a8dc79, SlotHash: 0x6a05d6bc, Name: "0x639ca278", GunName: "0x13a8dc79", Story: false},
	{KitHash: 0x64572c77, AwardHash: 0xf02040be, GunHash: 0x29eb8ae0, SlotHash: 0xe21f83c8, Name: "0x64572c77", GunName: "0x29eb8ae0", Story: true},
	{KitHash: 0x6856d78e, AwardHash: 0xbb83dafe, GunHash: 0x9b877501, SlotHash: 0xa67d2c84, Name: "0x6856d78e", GunName: "0x9b877501", Story: false},
	{KitHash: 0x6e8770ba, AwardHash: 0x454a2160, GunHash: 0x4969611c, SlotHash: 0xc486ce2b, Name: "0x6e8770ba", GunName: "0x4969611c", Story: false},
	{KitHash: 0x6ff3db61, AwardHash: 0x564030bf, GunHash: 0x5dd5e66d, SlotHash: 0x055baf0c, Name: "0x6ff3db61", GunName: "0x5dd5e66d", Story: false},
	{KitHash: 0x73196453, AwardHash: 0x12746578, GunHash: 0x3db03763, SlotHash: 0xe6700882, Name: "0x73196453", GunName: "0x3db03763", Story: false},
	{KitHash: 0x79e5735b, AwardHash: 0xf12f8824, GunHash: 0x62315124, SlotHash: 0x55c29e75, Name: "0x79e5735b", GunName: "0x62315124", Story: false},
	{KitHash: 0x8d73e454, AwardHash: 0x78cc057f, GunHash: 0xec26da4a, SlotHash: 0xc42b23af, Name: "0x8d73e454", GunName: "0xec26da4a", Story: false},
	{KitHash: 0x92ac39dc, AwardHash: 0xcd5b9b5f, GunHash: 0x218cbd7d, SlotHash: 0x36f489ad, Name: "0x92ac39dc", GunName: "0x218cbd7d", Story: false},
	{KitHash: 0x95ce7b6c, AwardHash: 0xc33fcfb1, GunHash: 0x63701876, SlotHash: 0x5ea59a44, Name: "0x95ce7b6c", GunName: "0x63701876", Story: false},
	{KitHash: 0x97e22c2f, AwardHash: 0x3450bac5, GunHash: 0x5875b5dc, SlotHash: 0xbe0ca251, Name: "0x97e22c2f", GunName: "0x5875b5dc", Story: false},
	{KitHash: 0x9d09b5d0, AwardHash: 0xd64cc074, GunHash: 0x29eb8ae0, SlotHash: 0xe21f83c8, Name: "0x9d09b5d0", GunName: "0x29eb8ae0", Story: false},
	{KitHash: 0x9da186b7, AwardHash: 0x40156341, GunHash: 0x9b877501, SlotHash: 0xa67d2c84, Name: "0x9da186b7", GunName: "0x9b877501", Story: false},
	{KitHash: 0x9f65abb0, AwardHash: 0x92e4eb4f, GunHash: 0xb371b958, SlotHash: 0x28c55020, Name: "0x9f65abb0", GunName: "0xb371b958", Story: false},
	{KitHash: 0xa0bb0fa6, AwardHash: 0xb59506d9, GunHash: 0xf238661c, SlotHash: 0x8840974a, Name: "0xa0bb0fa6", GunName: "0xf238661c", Story: false},
	{KitHash: 0xa634a68b, AwardHash: 0x42823172, GunHash: 0x8a47693c, SlotHash: 0x6d6a06cf, Name: "0xa634a68b", GunName: "0x8a47693c", Story: false},
	{KitHash: 0xa8151ff9, AwardHash: 0x654b13d5, GunHash: 0x63701876, SlotHash: 0x5ea59a44, Name: "0xa8151ff9", GunName: "0x63701876", Story: false},
	{KitHash: 0xa9d4522f, AwardHash: 0x70dc74cf, GunHash: 0xf238661c, SlotHash: 0x8840974a, Name: "0xa9d4522f", GunName: "0xf238661c", Story: false},
	{KitHash: 0xab657cd9, AwardHash: 0x4f86a3e5, GunHash: 0xb46f4efe, SlotHash: 0x8dd79903, Name: "0xab657cd9", GunName: "0xb46f4efe", Story: false},
	{KitHash: 0xb042ca80, AwardHash: 0x14693624, GunHash: 0x13a8dc79, SlotHash: 0x6a05d6bc, Name: "0xb042ca80", GunName: "0x13a8dc79", Story: false},
	{KitHash: 0xb1ac303b, AwardHash: 0x8219cf9b, GunHash: 0xa0f6d6a7, SlotHash: 0xf9c2df2e, Name: "0xb1ac303b", GunName: "0xa0f6d6a7", Story: false},
	{KitHash: 0xb45b016e, AwardHash: 0x4d6ecbbf, GunHash: 0xb0942fb7, SlotHash: 0x27608c92, Name: "0xb45b016e", GunName: "0xb0942fb7", Story: false},
	{KitHash: 0xb8c92e0f, AwardHash: 0x8433d1d5, GunHash: 0x8d6185fc, SlotHash: 0x4e4e82c8, Name: "0xb8c92e0f", GunName: "0x8d6185fc", Story: false},
	{KitHash: 0xc40f3ec4, AwardHash: 0x6634646a, GunHash: 0x5ea6e528, SlotHash: 0x7fd4b26a, Name: "0xc40f3ec4", GunName: "0x5ea6e528", Story: false},
	{KitHash: 0xc487db86, AwardHash: 0xeac2a9ab, GunHash: 0x5dd5e66d, SlotHash: 0x055baf0c, Name: "0xc487db86", GunName: "0x5dd5e66d", Story: false},
	{KitHash: 0xc8db537a, AwardHash: 0x7e5a91ca, GunHash: 0x5875b5dc, SlotHash: 0xbe0ca251, Name: "0xc8db537a", GunName: "0x5875b5dc", Story: false},
	{KitHash: 0xcfe4614a, AwardHash: 0xb4f4f106, GunHash: 0xa96d4140, SlotHash: 0x2522b031, Name: "0xcfe4614a", GunName: "0xa96d4140", Story: false},
	{KitHash: 0xd127a8df, AwardHash: 0x46ff747c, GunHash: 0x298d4e30, SlotHash: 0x57d30765, Name: "0xd127a8df", GunName: "0x298d4e30", Story: false},
	{KitHash: 0xd1f59b29, AwardHash: 0xdb1939fd, GunHash: 0x3db03763, SlotHash: 0xe6700882, Name: "0xd1f59b29", GunName: "0x3db03763", Story: false},
	{KitHash: 0xd6856f41, AwardHash: 0xeeeb4dcc, GunHash: 0xcf339c0d, SlotHash: 0x15cab0cf, Name: "0xd6856f41", GunName: "0xcf339c0d", Story: false},
	{KitHash: 0xdb02c2bc, AwardHash: 0x4887fea3, GunHash: 0xa856495a, SlotHash: 0x733bbff2, Name: "0xdb02c2bc", GunName: "0xa856495a", Story: false},
	{KitHash: 0xdbcadd80, AwardHash: 0x38681045, GunHash: 0x5694b416, SlotHash: 0xcc276ee2, Name: "0xdbcadd80", GunName: "0x5694b416", Story: false},
	{KitHash: 0xdd6a1fb3, AwardHash: 0x27aea44a, GunHash: 0xb0942fb7, SlotHash: 0x27608c92, Name: "0xdd6a1fb3", GunName: "0xb0942fb7", Story: false},
	{KitHash: 0xe2d331af, AwardHash: 0xa33e3cab, GunHash: 0xd20c3144, SlotHash: 0xce7b3dbb, Name: "0xe2d331af", GunName: "0xd20c3144", Story: false},
	{KitHash: 0xe2e00556, AwardHash: 0xba66eed4, GunHash: 0xedda1bf8, SlotHash: 0xb548f796, Name: "0xe2e00556", GunName: "0xedda1bf8", Story: false},
	{KitHash: 0xe467d276, AwardHash: 0x40c7afa7, GunHash: 0xa0f6d6a7, SlotHash: 0xf9c2df2e, Name: "0xe467d276", GunName: "0xa0f6d6a7", Story: false},
	{KitHash: 0xe4e24e72, AwardHash: 0x0e747543, GunHash: 0x5dd5e66d, SlotHash: 0x055baf0c, Name: "0xe4e24e72", GunName: "0x5dd5e66d", Story: false},
	{KitHash: 0xe60b1c1f, AwardHash: 0xcd878674, GunHash: 0x63701876, SlotHash: 0x5ea59a44, Name: "0xe60b1c1f", GunName: "0x63701876", Story: false},
	{KitHash: 0xe96513dc, AwardHash: 0x6de98e37, GunHash: 0x2f824957, SlotHash: 0xa09e1e6f, Name: "0xe96513dc", GunName: "0x2f824957", Story: false},
	{KitHash: 0xec0bdc6a, AwardHash: 0x7cae99e8, GunHash: 0x5dd5e66d, SlotHash: 0x055baf0c, Name: "0xec0bdc6a", GunName: "0x5dd5e66d", Story: false},
	{KitHash: 0xf1652289, AwardHash: 0xa92dda67, GunHash: 0x73c0e6bd, SlotHash: 0x04603bfb, Name: "0xf1652289", GunName: "0x73c0e6bd", Story: false},
	{KitHash: 0xf7d3f9b2, AwardHash: 0x854cd0e7, GunHash: 0x817f229b, SlotHash: 0x9aaba63a, Name: "0xf7d3f9b2", GunName: "0x817f229b", Story: false},
	{KitHash: 0xf80bfc1e, AwardHash: 0xfcbec834, GunHash: 0xc4e9d4ed, SlotHash: 0xe865fab8, Name: "0xf80bfc1e", GunName: "0xc4e9d4ed", Story: false},
	{KitHash: 0xf823d5f4, AwardHash: 0xd7a0b677, GunHash: 0x362c337e, SlotHash: 0x8fc3c407, Name: "0xf823d5f4", GunName: "0x362c337e", Story: false},
	{KitHash: 0xfa45f3cf, AwardHash: 0xb7c7eac2, GunHash: 0x9fcad864, SlotHash: 0x8f9ed57c, Name: "0xfa45f3cf", GunName: "0x9fcad864", Story: false},
	{KitHash: 0xffb3151d, AwardHash: 0x611174da, GunHash: 0x817f229b, SlotHash: 0x9aaba63a, Name: "0xffb3151d", GunName: "0x817f229b", Story: false},
}
