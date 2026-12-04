package gta6

// Real 100% completion datasets extracted directly from Save Garage v1.48.0 (GPL-3.0):
//   - engine/completiondata.py: 130 stunt jumps (incl. 130th 0x60b335d5), 25 base jumps, 242 bridges/knife flights
//   - engine/robberies.py:      149 writable robbery locations & 13 likely vault banks (Discovery 0x940e954d)
//   - engine/activities2.py:    9 Hit 'n' Run VC races, 7 ContentPools ContentIds, 7 ScriptContentPersistent keys
//   - engine/collectibles2.py:  12 proven magazines, 480 collectible cards, 34 luxury watches (0xe4fcc5fa)
//   - engine/checklist.py:      35 100% checklist lines & float32 screen-order weights (sum = 100)

const (
	BlockDiscovery        uint32 = 0x940e954d
	BlockCollectibles     uint32 = 0xe4fcc5fa
	BlockContentPools     uint32 = 0xba7a26ca
	BlockScriptPersistent uint32 = 0xc5c89169

	KeyDiscFlagState = "$0xe7c7e525" // FlagState
	KeyDiscName      = "$0xacec22be" // Name
	KeyDiscFlags     = "$0x56df0684" // StateFlags

	KeyCollUnique   = "$0xbc515b02" // UniqueCollectibles
	KeyCollInfinite = "$0xa474d047" // InfiniteCollectibles
	KeyCollKeys     = "$0x2c99b768" // keys
	KeyCollTime     = "$0xa7cc5745" // timestampsSec
	KeyCollFlags    = "$0xcab27d5f" // stateFlags
	KeyCollCount    = "$0x69e24cfe" // foundCounts
	KeyCollTurnedIn = "$0x9607f9af" // turnedInCounts
)

var stuntJumpHashes = []uint32{
	0x011ee08f, 0x01a33da4, 0x08c932bb, 0x0c502675, 0x0c900c07, 0x0e21e0eb, 0x105e920c, 0x125302be,
	0x13c25f39, 0x16e21f8c, 0x17ceb165, 0x18823e2f, 0x1b88834a, 0x1fcc27aa, 0x24f5ae57, 0x25e2d344,
	0x2fbc25bc, 0x2ff538ab, 0x30f0e1b9, 0x32417154, 0x3504d25d, 0x373d542f, 0x377e2232, 0x3c75f6cc,
	0x3f2ba53a, 0x3f8f1b57, 0x4166c660, 0x41ed8b56, 0x44dd4183, 0x46f27850, 0x48c74474, 0x4a80ce4d,
	0x4b79e561, 0x4d933cb0, 0x52eb6f34, 0x539f8131, 0x54aa62be, 0x559c7f38, 0x55d2c2b4, 0x58a4c853,
	0x593d7116, 0x59595ae4, 0x5a422dd7, 0x5b7a79e4, 0x5e763118, 0x5e98869c, 0x601d27c0, 0x60b335d5,
	0x62850abd, 0x6290d1bc, 0x657ebfd1, 0x691b8672, 0x6d387e11, 0x7118f4a5, 0x7467d053, 0x752a6268,
	0x75b418f5, 0x788cb89d, 0x78dd4c11, 0x79bbbacb, 0x7c7d34c6, 0x7d8b886b, 0x7e56e367, 0x7f0ba314,
	0x85d18b51, 0x88330501, 0x8e053b2a, 0x8ed57340, 0x9040ae2e, 0x9091783d, 0x92ec799f, 0x944b917c,
	0x958ea035, 0x96ceebce, 0x976ea50d, 0x9c63a76d, 0x9d4d1a7f, 0xa17a84c9, 0xa1d16713, 0xa5aef8d8,
	0xa91d7c20, 0xab20f637, 0xadfa3106, 0xaec7c278, 0xb0196546, 0xb0b9812d, 0xb31668b1, 0xb3b0bab3,
	0xb5435cae, 0xb60120ef, 0xb626d016, 0xb7a66c81, 0xb85fd62e, 0xba78a15f, 0xbd923a5b, 0xbe559d13,
	0xbe61ac82, 0xbf96c584, 0xc4faeec7, 0xc66fc8a4, 0xc670813c, 0xc6db2963, 0xcb262fb4, 0xccac12a8,
	0xcf5fc9c5, 0xd093870d, 0xd14b81ab, 0xd192446b, 0xd1f3fab5, 0xd1f68892, 0xd4124e89, 0xd4f5105d,
	0xd5cf9d99, 0xd6b6df87, 0xd935cb32, 0xd9864cce, 0xdc573b3e, 0xdcc2b4ef, 0xdf13d6ac, 0xe16e9528,
	0xe2244e3d, 0xe24ba0d2, 0xe98e410c, 0xebc5ec72, 0xee50908e, 0xef6c7c1e, 0xf97f47ca, 0xf9f87031,
	0xfa0ede68, 0xfa94d6c5,
}

var baseJumpHashes = []uint32{
	0x00d37f7e, 0x2e659782, 0x33660bdf, 0x4b1f92f9, 0x5fbc2528, 0x6529959d, 0x678823fa, 0x74ca74bc,
	0x787ad1e0, 0x80bedf2f, 0x82a9d80c, 0x83b4e4c6, 0x9dd99902, 0x9edfcc01, 0x9fcfcdb7, 0xa5b8dcbf,
	0xc3e3f933, 0xc68b69bd, 0xcd240fa5, 0xd2cade3c, 0xed5a8256, 0xf07b85e8, 0xf5f2dfe7, 0xf8008cf3,
	0xfec8e89f,
}

var bridgeAndKnifeHashes = []uint32{
	0x00f581fb, 0x020b4d28, 0x0213b8a7, 0x025a1674, 0x0344bfeb, 0x0357a8e5, 0x05dd9cac, 0x0809c20f,
	0x08d436c0, 0x09231bd7, 0x0a47b971, 0x0ac4d013, 0x0af2fa79, 0x0c13a8ff, 0x0d96faf7, 0x0eba434b,
	0x0f70a7e9, 0x1129f71f, 0x123bae9f, 0x1723b89c, 0x183096fe, 0x18b1a6f8, 0x1974a595, 0x19f5f481,
	0x1c725b4b, 0x1cb803c7, 0x1ce0eb61, 0x202d6e43, 0x22eefdd9, 0x23d52189, 0x24382ad2, 0x25019e77,
	0x2665216d, 0x26c6218d, 0x27b52345, 0x28fd9ebd, 0x2a284189, 0x2aaa084e, 0x2ab0c6a8, 0x2bd33b2f,
	0x2cbc5b37, 0x2d47c46f, 0x2d4db59c, 0x2dcdaca9, 0x2df1c30e, 0x2edbc51f, 0x317ef7ce, 0x320734e0,
	0x332ff582, 0x337847bd, 0x341a3c1a, 0x35b31df8, 0x3849dd79, 0x38568a26, 0x39221922, 0x39b184a6,
	0x3cfdce23, 0x3dc7522b, 0x3f95d755, 0x3ff345a5, 0x40825258, 0x41e1993b, 0x41e70b9b, 0x44757dac,
	0x471d5527, 0x47206146, 0x47d83d92, 0x48821fc4, 0x4ae5035f, 0x4b9c7fd5, 0x4f1173e1, 0x50100729,
	0x5116b407, 0x5116b582, 0x51657300, 0x51f1da72, 0x523d21a6, 0x53647e29, 0x551d3097, 0x5694f1b2,
	0x5816ea87, 0x58cf2623, 0x59950d80, 0x59bca626, 0x59d4ddb1, 0x5c31e538, 0x5c64ab57, 0x5e401a88,
	0x5f9821b1, 0x630c692b, 0x6394c1a8, 0x63b6cbda, 0x643c81e5, 0x686d7d0f, 0x69cfd0d0, 0x69d07a10,
	0x6bab5a75, 0x6bcd32e7, 0x6bfb171d, 0x6d56f11b, 0x6e327d08, 0x7320d769, 0x73f064af, 0x742b8e43,
	0x744d5d3e, 0x7495d600, 0x74de4e70, 0x76148139, 0x767b1717, 0x76905c13, 0x77a71568, 0x77b08bf5,
	0x78204b07, 0x7ac3dff0, 0x7aef4d19, 0x7b0242d6, 0x7b8de296, 0x7bdc57ca, 0x7be59364, 0x7c030329,
	0x7d9cbdb3, 0x7decaf49, 0x7e808a37, 0x7fe2862f, 0x815ce5c6, 0x81e91db5, 0x82ba768a, 0x82e4f979,
	0x838385b4, 0x83f4ec0b, 0x84d429ac, 0x866a9e0c, 0x868114d4, 0x89b295d6, 0x8a9336ac, 0x8d977ebb,
	0x8e0d0bd2, 0x8e6916f5, 0x912b3d8f, 0x93b474d6, 0x93d47bc9, 0x95953e01, 0x95ae3114, 0x973cc978,
	0x98100555, 0x984d3e15, 0x9a614ff8, 0x9e2d607e, 0x9e5cf14b, 0xa2ee4924, 0xa3a46531, 0xa4c5cb84,
	0xa63c9cbe, 0xa90176a3, 0xa9d97c52, 0xabaeb24c, 0xabbc1708, 0xac9d92d1, 0xaefb8ba2, 0xaf1c78ce,
	0xaf5144f5, 0xb027188a, 0xb02e1560, 0xb099e9cb, 0xb0bf6723, 0xb18664dc, 0xb214522d, 0xb2d352b0,
	0xb4266550, 0xb4636c65, 0xb65abcdc, 0xb7bc87ce, 0xb7c3d411, 0xb7c47a8a, 0xb8cca887, 0xbadb3347,
	0xbb95d6db, 0xbc221e68, 0xbce8b8d8, 0xbd702c0a, 0xbe5c031b, 0xbec111cb, 0xbff78e0c, 0xc02d017c,
	0xc257f96f, 0xc275cc10, 0xc5d926c6, 0xc7d2f575, 0xc8dc08fd, 0xc96a728e, 0xca79e01f, 0xcaf0b658,
	0xcb0cdade, 0xccb3c3d9, 0xcd300831, 0xcd74a2d4, 0xcf0e1445, 0xcf858236, 0xd1047324, 0xd22a3a86,
	0xd37218a0, 0xd482fd85, 0xd56dbb7d, 0xd62e9f2a, 0xd70a17ed, 0xd75e295d, 0xd8e4c177, 0xd92038c4,
	0xd93a081b, 0xdcbcc23e, 0xdd33fa48, 0xdd7a21bf, 0xdd92b1c5, 0xde759e4a, 0xde99b389, 0xdfed72ca,
	0xe3842ff1, 0xe3c3b1db, 0xe41c3216, 0xe7b926b1, 0xeb2efa41, 0xeb670059, 0xef0aedec, 0xef89c2af,
	0xf04e0f5c, 0xf1e8faa4, 0xf2756387, 0xf3f80730, 0xf426f69e, 0xf4402009, 0xf5bb8e22, 0xf6d0e96e,
	0xf6dd8917, 0xf6e4d4be, 0xf7bc6981, 0xfa30b568, 0xfa3ff29b, 0xfc00abce, 0xfccf9242, 0xfe2bd295,
	0xfeef3372, 0xffa456e0,
}

type robberyLocSpec struct {
	Hash  uint32
	Type  string
	Label string
}

var writableRobberyLocs = []robberyLocSpec{
	{0xf11a988d, "fleeca", "Fleeca - Downtown"},
	{0x7766a407, "fleeca", "Fleeca - Key Lento"},
	{0x2b180578, "fleeca", "Fleeca - Ocean Beach"},
	{0x6f955edd, "fleeca", "Fleeca - Ocean Beach"},
	{0x0c2f516b, "fleeca", "Fleeca - Peacock Bay"},
	{0x22c7ce5a, "fleeca", "Fleeca - Tequesta"},
	{0xb23735cd, "fleeca", "Fleeca - VCIA"},
	{0x1566072a, "fleeca", "Fleeca - Washington Beach"},
	{0x7e8e1a62, "lombank", "Lombank - Bayside"},
	{0xc55cca6c, "lombank", "Lombank - Downtown"},
	{0x1dcac6d7, "lombank", "Lombank - Ocean Beach"},
	{0x4e0ef11d, "lombank", "Lombank - Ocean Beach"},
	{0xe9f95df9, "lombank", "Lombank - Ocean Beach"},
	{0x9daaa2f6, "lombank", "Lombank - Peacock Bay"},
	{0xa1eac464, "shorefront", "ShoreFront - Ambrosia"},
	{0x07b6e194, "shorefront", "ShoreFront - Downtown"},
	{0x03aa7058, "shorefront", "ShoreFront - Ocean Beach"},
	{0xe5ca5fc6, "shorefront", "ShoreFront - Ocean Beach"},
	{0x2b79e9b6, "shorefront", "ShoreFront - Rockridge"},
	{0xed362a35, "shorefront", "ShoreFront - Watson Bay"},
	{0xa973392d, "otherbank", "Druthers State Bank"},
	{0x9b0e2588, "otherbank", "Gibson Brothers Bank"},
	{0xb0246bc1, "payday", "Cash Flow"},
	{0xd5b94534, "payday", "Payday Loans Store - Little Cuba"},
	{0xedde6d45, "payday", "Payday Loans Store - Rockridge"},
	{0xbf67d280, "payday", "Payday Loans Store - Southside"},
	{0x0f8eecb0, "payday", "Payline Loans 247"},
	{0xf81da5ed, "payday", "Quick Buck - Hamlet"},
	{0xc3119f9e, "payday", "Quick Buck - La Perle"},
	{0xbecb39d8, "jewelry", "All That Glitters"},
	{0x58cf004b, "jewelry", "Ayoka Jewelers"},
	{0x0179139d, "jewelry", "Blanc & Giroux"},
	{0xffb6d4a4, "jewelry", "Brilliant Cuts"},
	{0x89602855, "jewelry", "Covgari"},
	{0x47cc4c94, "jewelry", "Crown Jewels"},
	{0xcbac4a98, "jewelry", "Donovan Banks & Co."},
	{0xb349f375, "jewelry", "ICEGEM Diamonds & Watches"},
	{0x16ac21b3, "jewelry", "Kowalski"},
	{0x32ebec61, "jewelry", "Legendary Custom Jewelry"},
	{0x66a032cd, "jewelry", "Marshal's"},
	{0xcaa6518e, "jewelry", "Peacock"},
	{0xbc9492c2, "jewelry", "Plush"},
	{0x6a9ef610, "jewelry", "Richardson Jewelry & Diamonds"},
	{0xf9dbbf07, "jewelry", "Rococo Rich"},
	{0x428c8127, "jewelry", "Roval Jewelry"},
	{0x827f773c, "jewelry", "Skala"},
	{0xdf2db5c7, "jewelry", "The Jewelry Place"},
	{0xa392952e, "jewelry", "The Siren's Chest"},
	{0xf96c2437, "jewelry", "Victoria Lee Jeweler"},
	{0x623f0093, "pawn", "Avery Pawn"},
	{0xb57115fe, "pawn", "Buck's Jewelry & Pawn"},
	{0x76ec4459, "pawn", "Casa de Empeño"},
	{0x37e744ca, "pawn", "Dorado Pawn Shop"},
	{0x2d638f9a, "pawn", "Down Town Pawn"},
	{0xe5454bee, "pawn", "Ernesto's Pawn"},
	{0xd28cd5fa, "pawn", "Fast Cash"},
	{0xb2660dd9, "pawn", "Florence & Co."},
	{0x21d99007, "pawn", "Hamlet Pawn"},
	{0xe88ce2b2, "pawn", "Joyeria Empeños"},
	{0x77f44c32, "pawn", "Pawn City"},
	{0x3f25767f, "pawn", "Pawn Stash"},
	{0x20d8b5db, "pawn", "Timeless Peculiars"},
	{0xffe1c6ce, "pawn", "Vice City Pawn"},
	{0x4d08abbc, "pawn", "White Sand Jewelry Pawn"},
	{0x59124834, "convenience", "247 - Bayside"},
	{0xe60a0b3d, "convenience", "247 - Belville"},
	{0x0bab32ce, "convenience", "247 - Downtown"},
	{0x45bb24f9, "convenience", "247 - Emerald Springs"},
	{0x31211e9a, "convenience", "247 - Hamlet"},
	{0xaee411c4, "convenience", "247 - Key Lento"},
	{0x02ac6134, "convenience", "247 - Millport"},
	{0x6b1d9c99, "convenience", "247 - Ocean Beach"},
	{0xffb926cb, "convenience", "247 - Port Gellhorn"},
	{0xcb1a5297, "convenience", "247 - Waning Sands"},
	{0xb250c982, "convenience", "247 - Washington Beach"},
	{0x2b95adf0, "convenience", "247 - West Kalaga"},
	{0xfaec63b5, "convenience", "247 - West Vice-Dale County"},
	{0x779f8d42, "convenience", "Alpha Convenience Store - Belville"},
	{0xb1b87b00, "convenience", "Alpha Convenience Store - Gellhorn"},
	{0xf2f92fff, "convenience", "Blessed Food Market"},
	{0xd62ec2ce, "convenience", "Bunch Farms Country Store"},
	{0x22a6e5a1, "convenience", "Cane Grocery"},
	{0xd146b65b, "convenience", "Dale's Shopwell"},
	{0xd8e7cb0b, "convenience", "Delgado & Sons"},
	{0x69fddb54, "convenience", "Eager Beaver Express"},
	{0x90c3765c, "convenience", "Emerald Springs Country Store"},
	{0x9adfda57, "convenience", "Emilio's Auto Center Food Store"},
	{0x975d27c5, "convenience", "Globe Oil Food Center - Crosstown"},
	{0xd55baccd, "convenience", "Globe Oil Food Center - Hamlet"},
	{0x4ce53748, "convenience", "Huck's Pump N Go"},
	{0xc79987f5, "convenience", "Hugo's Quick-Mart"},
	{0x63149819, "convenience", "Jim's Mini Mart"},
	{0x4647837b, "convenience", "LTD Food Mart - Capri"},
	{0x9b4c698d, "convenience", "LTD Food Mart - Hamlet"},
	{0x6f2e2636, "convenience", "LTD Food Mart - Ocean Beach"},
	{0x5ff9fcd3, "convenience", "Leonida Key Lento Mini Mart"},
	{0x9d630954, "convenience", "Leonida Truck Stop"},
	{0x7f6f79ad, "convenience", "Poppers Convenience Store"},
	{0x440c291e, "convenience", "Quick Picks Mini Mart"},
	{0x4b7f9792, "convenience", "RON Stop'N'Snack - Balsero"},
	{0xa8f78a48, "convenience", "RON Stop'N'Snack - Balsero"},
	{0x59e19801, "convenience", "RON Stop'N'Snack - Bayside"},
	{0xc7abe44a, "convenience", "RON Stop'N'Snack - Little Cuba"},
	{0xdeaf37ba, "convenience", "RON Stop'N'Snack - Salton"},
	{0x79eca914, "convenience", "RON Stop'N'Snack - Southside"},
	{0xd9e40fe7, "convenience", "RON Stop'N'Snack - Washington Beach"},
	{0x590f5f17, "convenience", "Ramon's Groceries"},
	{0xaa369fcc, "convenience", "Randy's Big Gas Mart"},
	{0xb4138891, "convenience", "Redshaw's General Store"},
	{0x2e364eaa, "convenience", "Rico's Convenience Store"},
	{0x863e76c7, "convenience", "Righto Cash & Carry"},
	{0xef5c3bd1, "convenience", "Trotman's Supermarket"},
	{0x73d254b9, "convenience", "Tucker's Citrus Farms"},
	{0xaa24df40, "convenience", "Vetiver Minimarket"},
	{0x76e8aa7a, "convenience", "Wells Rosa"},
	{0x65689e79, "convenience", "XYZ Market"},
	{0x59e0db98, "convenience", "Xero Food Mart - Ambrosia"},
	{0xf3c726b7, "convenience", "Xero Food Mart - Belville"},
	{0x7563e914, "convenience", "Xero Food Mart - Buckskin Swamp"},
	{0xcf3fa435, "convenience", "Xero Food Mart - Buckskin Swamp"},
	{0x1bbcb6f3, "convenience", "Xero Food Mart - Capri"},
	{0xba991f38, "convenience", "Xero Food Mart - Crosstown"},
	{0x1d4eb308, "convenience", "Xero Food Mart - Grassrivers"},
	{0xb36c8845, "convenience", "Xero Food Mart - Grassrivers"},
	{0x16942e4a, "convenience", "Xero Food Mart - La Perle"},
	{0xd1c33c01, "convenience", "Xero Food Mart - Millport"},
	{0x242b298c, "convenience", "Xero Food Mart - Rockridge"},
	{0x83fed7a1, "convenience", "Xero Food Mart - Salton"},
	{0x8c147a96, "convenience", "Xero Food Mart - South Kelly County"},
	{0xd6034104, "convenience", "Xero Food Mart - Southside"},
	{0x5dbc7382, "convenience", "Xero Food Mart - Southwind"},
	{0xec919f83, "convenience", "Xero Food Mart - Tequesta"},
	{0xdfb782a4, "convenience", "Xero Food Mart - Waning Sands"},
	{0x16703b0b, "convenience", "¡Superprecios! Market"},
	{0xed282625, "convenience", "Sugar Shack"},
	{0xe84c867e, "liquor", "Ambrosia Liquors"},
	{0xc36b9e22, "liquor", "Corked Wine Bank"},
	{0xada38d42, "liquor", "Discount Liquors"},
	{0xcbcf59dd, "liquor", "Dutch Courage"},
	{0x66766cdb, "liquor", "Liquor Store"},
	{0x7927fc97, "liquor", "Ocean Beach Liquor"},
	{0x7ce0aade, "liquor", "One Stop Liquor - Key Lento"},
	{0x03040242, "liquor", "One Stop Liquor - Ocean Beach"},
	{0x74b5f13b, "liquor", "Palmis Liquor"},
	{0xa6bc8c2f, "liquor", "Three Sheets Liquor"},
	{0xd51cefaa, "liquor", "Uncle Jack's Liquor - Bayside"},
	{0x6f11c9d9, "liquor", "Uncle Jack's Liquor - Port Gellhorn"},
	{0x75489175, "liquor", "Uncle Jack's Liquor - Tequesta"},
	{0xd8d1e843, "liquor", "Zak's Liquor"},
}

var likelyVaultBanks = []uint32{
	0xf11a988d, 0x6f955edd, 0x0c2f516b, 0x22c7ce5a, 0xb23735cd, 0x1566072a, 0x7e8e1a62, 0xc55cca6c,
	0x4e0ef11d, 0xe9f95df9, 0x03aa7058, 0xa973392d, 0x9b0e2588,
}

var hitNRunVCRaces = []uint32{
	0x3cb1207f, 0xba1e9b50, 0xc85c8052, 0x62fc6d09, 0xc84cb7ac, 0x45ed32eb, 0xd88ca927, 0x1cd960c4,
	0x35dfe3cc,
}

// Save Garage 1.49.0 activities2.py:332-338: 7 VC_CONTENT + 3 VC_SEEN = 10 VC ContentIds, plus 1 Mud Club ContentId
var hitNRunVCContentIDs = []int64{
	6334385001094751131,
	521774534752102351,
	3380810845478347079,
	373054022393986083,
	3450806930772571095,
	2413104552787650522,
	5902656830207047447,
	566092368577751366,
	5011198388505251623,
	6317117338289436623,
}

var mudClubContentIDs = []int64{
	2039622518256011525,
}

var allRaceHashes = []uint32{
	0x063f3aef, 0x138ed13e, 0x1545ad16, 0x1759b54c, 0x1cd960c4, 0x2c40df1a, 0x2df90ee6, 0x35dfe3cc,
	0x3998e6ec, 0x39ef7a77, 0x3a97b294, 0x3bc1fa0e, 0x3cb1207f, 0x40500734, 0x45ed32eb, 0x4849131c,
	0x520f3da1, 0x62fc6d09, 0x7a88f79b, 0x8a528867, 0x933828f9, 0x959544ac, 0x968b33a9, 0xa9710164,
	0xaad55c3d, 0xb9dffa52, 0xba1e9b50, 0xbc6ebba5, 0xbf54853b, 0xc84cb7ac, 0xc85c8052, 0xcd8a21a6,
	0xd88ca927, 0xdc4de70d, 0xe2b74c00, 0xe9bf7da0, 0xecd5c9f9, 0xf2f6f630, 0xf600aec8, 0xfc237a04,
	0xff7f818a,
}

var droneVenues = []string{
	"ambrosia", "balsero", "buckskinswamp", "capri", "daltonisland", "downtown", "draperisland",
	"hamlet", "millport", "moreausawmill", "portgellhorn", "vicebeach", "waningsands", "watsonbay",
}

var droneFeeUnlockNames = []string{
	"unlock_story000_drone_racing_payment_ambrosia_paid",
	"unlock_story000_drone_racing_payment_balsero_paid",
	"unlock_story000_drone_racing_payment_buckskin_swamp_paid",
	"unlock_story000_drone_racing_payment_capri_paid",
	"unlock_story000_drone_racing_payment_dalton_island_paid",
	"unlock_story000_drone_racing_payment_downtown_paid",
	"unlock_story000_drone_racing_payment_draper_island_paid",
	"unlock_story000_drone_racing_payment_hamlet_paid",
	"unlock_story000_drone_racing_payment_millport_paid",
	"unlock_story000_drone_racing_payment_moreau_paid",
	"unlock_story000_drone_racing_payment_port_gellhorn_paid",
	"unlock_story000_drone_racing_payment_vice_beach_paid",
	"unlock_story000_drone_racing_payment_waning_sands_paid",
	"unlock_story000_drone_racing_payment_watson_bay_paid",
}

var hitNRunVCBestKeys = []uint32{
	0x7a5097fc, 0x46c130e2, 0xa798728b, 0x6ad2f905, 0x6fcc02f7, 0xb4c441aa, 0x13977f4f,
}

// Save Garage 1.49.0 engine/activities2.py:312-339 — full races line (PS5-tested 4 Dec 2026).
const mudClubPoolID uint32 = 0x9ec1083f

type raceGroupSpec struct {
	Key   string
	Label string
	Size  int64
}

var allRaceGroups = []raceGroupSpec{
	{"vcgroup", "Hit 'n' Run VC", 9},
	{"thrillbillymudclubgroup", "Thrillbilly Mud Club", 8},
	{"gellhornracewaygroup", "Gellhorn Raceway", 11},
	{"hamletboonespeedwaygroup", "Boone Speedway", 2},
	{"ambrosiagroup", "Ambrosia Raceway", 2},
	{"lcgroup", "Animal Crackers", 8},
}

var raceSeriesUnlockNames = []string{
	"unlock_racing_boone_speedway",
	"unlock_racing_gellhorn_raceyway",
	"unlock_racing_illegal_offroad_racing",
	"unlock_racing_illegal_street_racing",
	"unlock_racing_thrillbilly",
}

var provenMagazineHashes = []uint32{
	0x1740a366, 0x05063356, 0x4b05caad, 0x9bc2e95d, 0xb99ae042, 0x082aef7e, 0x34c31cda, 0xdbbb16b1,
	0xf0fad292, 0x8bfd8fef, 0x84c90081, 0xbddb04f2,
}

var provenWatchHashes = []uint32{
	0x7937bce7, 0x552974c7, 0x42fbd06c, 0x3292af9a, 0x20600b35, 0xf7d839fa, 0xe82f9aa9, 0x567a773d,
	0x44bcd3c2, 0x02a4a9ab, 0x5866552d, 0x751a8e9d, 0x0cceccb8, 0xf760a1dc, 0xe8f60507, 0xe3cafab1,
	0xd5795e0e, 0xe3e1fae3, 0xd5b05e80, 0xc01a3354, 0xb24d97bb, 0xf4d8229b, 0x13495f7d, 0x59736bd0,
	0xe3ac8044, 0x6b28682f, 0x5d61cca2, 0x4798a110, 0x39df059d, 0x2cfdebdb, 0x1d3b4c56, 0x103f325e,
	0x03f119c2, 0xf4dc7b95,
}

var provenCardHashes = []uint32{
	0x00f01fa2, 0x02d39699, 0x0343c784, 0x048d7be0, 0x049e23a3, 0x050c218c, 0x06c445b2, 0x077e70f7,
	0x08c8f7c2, 0x08fb3d65, 0x092176f0, 0x0a211716, 0x0ae56874, 0x0b5e4e80, 0x0c8425d7, 0x0d803ab7,
	0x0da43565, 0x0db76332, 0x0de8779b, 0x0ec8cc84, 0x0f292365, 0x0f489d54, 0x1012f014, 0x10154655,
	0x106d0e1a, 0x109d60e4, 0x10f2c7c7, 0x133604f0, 0x137b77d0, 0x13947c0a, 0x1400ef20, 0x1448d99e,
	0x14bd4f01, 0x14ce6f2d, 0x1510a096, 0x153b7d71, 0x154ab3df, 0x15b41cd5, 0x15dd4bcb, 0x165485f2,
	0x16d5af68, 0x176224ac, 0x189e765a, 0x18c5df20, 0x1901834a, 0x192e1dd8, 0x19d57817, 0x1a078da5,
	0x1b8aba5c, 0x1be6ce57, 0x1d4206b7, 0x1d782bea, 0x1db04e77, 0x1ef84be7, 0x1f241309, 0x1f9efe8f,
	0x20440a6a, 0x20736295, 0x21224c7f, 0x220e9418, 0x22364108, 0x232a8d5d, 0x23be296f, 0x24d59d1c,
	0x24de9824, 0x263f5855, 0x2643e352, 0x2703387e, 0x2a1f8754, 0x2a4de7b5, 0x2a7ad729, 0x2b088cfb,
	0x2b282f5d, 0x2bf4af29, 0x2d2fae79, 0x2df1f57b, 0x2e054e23, 0x2e092ba0, 0x2e58cad9, 0x2e5df19d,
	0x2e76183b, 0x2ea8a406, 0x2ea8be21, 0x2f888f16, 0x2f98ba8e, 0x2fa55a7c, 0x2fdd616b, 0x2feda9f6,
	0x2ff95c91, 0x2ffc0d8f, 0x303b5db5, 0x30545cfb, 0x305ea4a2, 0x30996ab4, 0x30c0b846, 0x31934269,
	0x3271ab33, 0x32e13752, 0x32f3cd36, 0x331a3317, 0x33e24a63, 0x340f43ae, 0x341ce88d, 0x34ddead6,
	0x351ae1d5, 0x352aec78, 0x36e3667a, 0x36e8d5b3, 0x376eba26, 0x3828bd3a, 0x386388c3, 0x386b274a,
	0x398583c2, 0x39e106d7, 0x39fb6a26, 0x3b6d2154, 0x3cb89cae, 0x3dacd128, 0x3df219a7, 0x3f354d82,
	0x3ff90023, 0x3ffcccce, 0x4050b116, 0x407d7114, 0x40dcd84c, 0x41af7863, 0x41d0bdf5, 0x42343ab7,
	0x42eddfca, 0x431072a0, 0x435704f8, 0x43b480e2, 0x43f750a4, 0x4405a8d8, 0x4459b221, 0x445f338f,
	0x44dae8b3, 0x453d6953, 0x455a340e, 0x45c614ed, 0x46288c46, 0x4657c20f, 0x46a57460, 0x46c45c76,
	0x470093f0, 0x4850c2f2, 0x48941959, 0x48f7bcd2, 0x4ac7f0df, 0x4af76a4f, 0x4bccff6b, 0x4c36ff68,
	0x4cb81f91, 0x4ce552cf, 0x4d01e51d, 0x4d3f38a3, 0x4de89038, 0x4e613e05, 0x4ee46f64, 0x4f1062af,
	0x4f602f8c, 0x500f931f, 0x50679dce, 0x508153b4, 0x50cdf5cf, 0x50f1e1ad, 0x5140ad28, 0x514a3436,
	0x514c6370, 0x51f0c6dd, 0x5300b78e, 0x5419be28, 0x55600f1e, 0x56932e79, 0x571f0c03, 0x579de0e2,
	0x57bfd80f, 0x57d4bf08, 0x58309dfa, 0x587acc34, 0x59c57d17, 0x5b41c467, 0x5bb7ec56, 0x5bc358b9,
	0x5be3221a, 0x5bfc8b0a, 0x5c5ff1a6, 0x5c8e41ce, 0x5d52749e, 0x5db33c04, 0x5e5bc632, 0x5eab2610,
	0x5ecd5d10, 0x5f09452e, 0x5fa2c633, 0x5fc2e954, 0x603cd250, 0x6107c6d0, 0x61928faa, 0x6203180e,
	0x620d0c57, 0x627feb34, 0x62a4557c, 0x62afce89, 0x62c191a7, 0x64ef2d07, 0x6594783f, 0x6659d2bf,
	0x66f11953, 0x673ef516, 0x6789b250, 0x67dc8559, 0x6940ca38, 0x69818e68, 0x6a66b4b9, 0x6a80ceaf,
	0x6b661eaf, 0x6b6f10f7, 0x6b9ec648, 0x6ba59690, 0x6c608f07, 0x6c6e29d4, 0x6d5f84e8, 0x6e1772d4,
	0x6f06a3da, 0x6f1cd701, 0x6fc07d27, 0x7020e158, 0x708daff3, 0x70aea6d9, 0x71eaf1c2, 0x721099cd,
	0x72ee9d8f, 0x7324880e, 0x7329b6ad, 0x7341ab52, 0x73d11232, 0x74314490, 0x7578d8bb, 0x75e96e06,
	0x763592f8, 0x776dea32, 0x77e5e66a, 0x77f0b5cc, 0x7818f724, 0x78922e61, 0x799ee75e, 0x79a860b4,
	0x79c3abc4, 0x7a2ad505, 0x7bff2e99, 0x7c92a41b, 0x7d4b1705, 0x7e7c2259, 0x7f0a9519, 0x7fb140e2,
	0x800d7c8a, 0x814bde98, 0x81c6da2c, 0x8233cd45, 0x828862ba, 0x82e1fe79, 0x830f3ee3, 0x83c356b6,
	0x841cceb8, 0x855fa773, 0x85ea4553, 0x86b8fb8b, 0x87046b41, 0x87b4e7f1, 0x88b7b6d9, 0x89826a64,
	0x8997d8ce, 0x8a0d4170, 0x8a56e7a3, 0x8b433016, 0x8c307541, 0x8c87e1d5, 0x8cffb5bf, 0x8d7539a8,
	0x8dfec2d8, 0x8e68a5d2, 0x905b2dc8, 0x90e341ef, 0x912ad862, 0x91de8e2a, 0x9243f182, 0x93b99652,
	0x94169672, 0x9780fc9d, 0x97a50bc8, 0x97c73a3b, 0x9878a8d4, 0x995a0d10, 0x9a0d66b5, 0x9a2458bb,
	0x9ac312b5, 0x9b7e440b, 0x9bbd9a9c, 0x9c302718, 0x9c327f87, 0x9d541504, 0x9d8a7381, 0x9da2089c,
	0x9e5de013, 0x9e8c5f38, 0x9ecc9b92, 0x9f0d8320, 0x9fea54ae, 0xa059e3de, 0xa12d802f, 0xa1397659,
	0xa18a53f9, 0xa267245f, 0xa31a4dd7, 0xa36d8c59, 0xa37bf492, 0xa6eea6bc, 0xa7eefdc2, 0xa8870043,
	0xa88eb28c, 0xa8f8a6b2, 0xa90e42dc, 0xa9660de6, 0xa9f8ab84, 0xaab63b7d, 0xaaf44d24, 0xabdc90aa,
	0xac419293, 0xac7088f0, 0xad78c423, 0xadcf3fc2, 0xaf16bad8, 0xaf4edfa8, 0xafa41321, 0xafa50449,
	0xafc55da3, 0xafd5868d, 0xb02cc92c, 0xb071fa32, 0xb0eaa998, 0xb1a147ee, 0xb20e375c, 0xb3760039,
	0xb3d1bde1, 0xb4a5d204, 0xb51c2cef, 0xb5484e80, 0xb59983a5, 0xb60960ed, 0xb6e7969f, 0xb70f8a81,
	0xb7e92849, 0xb95194d0, 0xb994ccef, 0xba057c5c, 0xbadd9b00, 0xbaf7745a, 0xbb862ca0, 0xbc824dfc,
	0xbd3486bd, 0xbdb9f6d0, 0xbf3ea6e9, 0xbfb94f95, 0xbfd206fb, 0xbfdb61e1, 0xc0172b83, 0xc0216890,
	0xc12ca6ff, 0xc15610e6, 0xc15aa621, 0xc1b9a927, 0xc2116bb5, 0xc30be253, 0xc3f6e7a3, 0xc4c45597,
	0xc4dde9b0, 0xc573f8fd, 0xc6181e1e, 0xc6d35567, 0xc6d47706, 0xc6f36a5e, 0xc7e45d2f, 0xc8d653ae,
	0xc8ea9878, 0xc9053093, 0xc9564945, 0xc95e17b4, 0xc9d2ce29, 0xca34b660, 0xca690080, 0xcbbb99ae,
	0xcca8c342, 0xcce23291, 0xcd135d16, 0xce29e394, 0xce5e68e1, 0xcf7537e3, 0xcfdb45fa, 0xd042a161,
	0xd0a624a5, 0xd1c83399, 0xd274f429, 0xd2a4f27f, 0xd3a2f817, 0xd41f1c72, 0xd477ad69, 0xd4fbc37a,
	0xd54d51bd, 0xd5b89747, 0xd5badc22, 0xd9558bac, 0xd98cf3c8, 0xda4ef492, 0xda632e8f, 0xdacfae14,
	0xdb26cc1d, 0xdc287a59, 0xdd120c4f, 0xdd3d61eb, 0xdd6228aa, 0xddb0cb10, 0xddb90a80, 0xdf3c54c5,
	0xdfdfbb20, 0xe02065d5, 0xe08f15a2, 0xe1b971f4, 0xe1d7e82f, 0xe1e95d20, 0xe23e1294, 0xe24d3dec,
	0xe2e8ad2e, 0xe31bef60, 0xe33a6d7a, 0xe3f4df6e, 0xe49629b7, 0xe5ee1416, 0xe7937d92, 0xe7e860ff,
	0xe8031239, 0xea22b147, 0xea68dcf2, 0xeabd9406, 0xebd4f621, 0xec773775, 0xed13c814, 0xeea3bcf7,
	0xeeb227a7, 0xef22a845, 0xef358d87, 0xef711b98, 0xef91f4b2, 0xf0531458, 0xf0a0ce00, 0xf0c56036,
	0xf10cc09c, 0xf114c845, 0xf1d4484b, 0xf2cc2369, 0xf4b78cdd, 0xf4d87bb4, 0xf50a7b2f, 0xf55317af,
	0xf6895f6b, 0xf694607c, 0xf69a5487, 0xf86da63b, 0xf8860e6b, 0xf9675d91, 0xf96fde74, 0xf9facab0,
	0xfa9daf56, 0xfabee403, 0xfb848249, 0xfd33c453, 0xfd41e095, 0xff358ccb, 0xff938ecf, 0xfff7d795,
}

type checklistLineWeight struct {
	QualHash uint32
	Weight   float32
}

var checklistWeights = []checklistLineWeight{
	{0xae6e9c22, 50.0}, // story
	{0x9cf7e52d, 6.0},  // optionaltasks
	{0x336165a1, 3.0},  // gangs
	{0xff8e60ab, 2.0},  // bankjobs
	{0x394a10cc, 2.0},  // paydayloans
	{0x03db1ca3, 2.0},  // smashngrabs
	{0x9fd5c77f, 2.0},  // stickups
	{0x986f9d9b, 2.0},  // narcotics
	{0x830d57d1, 2.0},  // jewelry
	{0xf2100f6e, 2.0},  // markedbills
	{0x7aee1fa5, 2.0},  // vaults
	{0x45d2d4c4, 2.0},  // vehiclesfenced
	{0x064b814a, 1.0},  // kenton
	{0x09055145, 1.0},  // cardsets
	{0x3854e2d1, 1.0},  // waink
	{0x3c1ff692, 1.0},  // underwater
	{0xa224761e, 1.0},  // magazines
	{0xe07dddc2, 1.0},  // meditation
	{0x66d7b9dd, 1.0},  // flamingos_or_playlists_1
	{0x69ed6abb, 1.0},  // flamingos_or_playlists_2
	{0x8b41af94, 1.0},  // styles
	{0xd70bb3fc, 1.0},  // races
	{0x785b43aa, 1.0},  // racechallenges
	{0x3568f5fe, 1.0},  // shootingranges
	{0xe92206e3, 1.0},  // videogames
	{0xda956bab, 1.0},  // pool
	{0xef2d00a2, 1.0},  // minigolf
	{0x57682bab, 1.0},  // hoops
	{0xed95c41d, 1.0},  // drones
	{0x0a1a8fe7, 1.0},  // stunts
	{0xa1a4b648, 1.0},  // challenges
	{0xa49f352b, 1.0},  // bret
	{0x7fdaf325, 1.0},  // vehicles
	{0x7f85cc27, 1.0},  // weapons
	{0xe759c3f0, 1.0},  // animals
}
