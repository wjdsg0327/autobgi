package moongazer

import "fmt"

// 取自望月 names.json 的 artifactSets.icon 中段，末位按实际部位替换。
var artifactSetIconIDs = map[string]string{
	"ADayCarvedFromRisingWinds":          "15044",
	"Adventurer":                         "10010",
	"ArchaicPetra":                       "15014",
	"AubadeOfMorningstarAndMoon":         "15043",
	"Berserker":                          "10005",
	"BlizzardStrayer":                    "14001",
	"BloodstainedChivalry":               "15008",
	"BraveHeart":                         "10002",
	"CelestialGift":                      "15045",
	"CrimsonWitchOfFlames":               "15006",
	"DeepwoodMemories":                   "15025",
	"DefendersWill":                      "10003",
	"DesertPavilionChronicle":            "15027",
	"DisenchantmentInDeepShadow":         "15046",
	"EchoesOfAnOffering":                 "15024",
	"EmblemOfSeveredFate":                "15020",
	"EmpyreanSojourn":                    "15050",
	"EpochalAdvent":                      "15049",
	"FinaleOfTheDeepGalleries":           "15040",
	"FlowerOfParadiseLost":               "15028",
	"FragmentOfHarmonicWhimsy":           "15035",
	"Gambler":                            "10008",
	"GildedDreams":                       "15026",
	"GladiatorsFinale":                   "15001",
	"GoldenTroupe":                       "15032",
	"HeartOfDepth":                       "15016",
	"HeartOfTheFurnace":                  "15048",
	"HuskOfOpulentDreams":                "15021",
	"Instructor":                         "10007",
	"Lavawalker":                         "14003",
	"LongNightsOath":                     "15039",
	"LuckyDog":                           "10011",
	"MaidenBeloved":                      "14004",
	"MarechausseeHunter":                 "15031",
	"MartialArtist":                      "10006",
	"NightOfTheSkysUnveiling":            "15041",
	"NighttimeWhispersInTheEchoingWoods": "15034",
	"NoblesseOblige":                     "15007",
	"NymphsDream":                        "15029",
	"ObsidianCodex":                      "15038",
	"OceanHuedClam":                      "15022",
	"PaleFlame":                          "15018",
	"PrayersForDestiny":                  "15010",
	"PrayersForIllumination":             "15009",
	"PrayersForWisdom":                   "15011",
	"PrayersToSpringtime":                "15013",
	"ResolutionOfSojourner":              "10001",
	"RetracingBolide":                    "15015",
	"ScarletProof":                       "15047",
	"Scholar":                            "10012",
	"ScrollOfTheHeroOfCinderCity":        "15037",
	"ShimenawasReminiscence":             "15019",
	"SilkenMoonsSerenade":                "15042",
	"SongOfDaysPast":                     "15033",
	"TenacityOfTheMillelith":             "15017",
	"TheExile":                           "10009",
	"ThunderingFury":                     "15005",
	"Thundersoother":                     "14002",
	"TinyMiracle":                        "10004",
	"TravelingDoctor":                    "10013",
	"UnfinishedReverie":                  "15036",
	"VermillionHereafter":                "15023",
	"ViridescentVenerer":                 "15002",
	"VourukashasGlow":                    "15030",
	"WanderersTroupe":                    "15003",
}

// artifactIconName 按望月 builds.js 的部位编号生成不含扩展名的缓存键。
func artifactIconName(setKey, slotKey string) string {
	iconID := artifactSetIconIDs[setKey]
	slotNum := map[string]int{"flower": 4, "plume": 2, "sands": 5, "goblet": 1, "circlet": 3}[slotKey]
	if iconID == "" || slotNum == 0 {
		return ""
	}
	return fmt.Sprintf("UI_RelicIcon_%s_%d", iconID, slotNum)
}
