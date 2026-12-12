// Package ingredientflow 实现料理收集进度与材料计划，不依赖主程序的数据库或扫描目录。
package ingredientflow

// Ingredient 表示一次制作使用的材料数量。
type Ingredient struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

// Recipe 是调用方提供的普通、特色或药剂配方；产量为零表示尚未核验。
type Recipe struct {
	Name         string       `json:"name"`
	Kind         string       `json:"kind"`
	Rarity       int          `json:"rarity"`
	Category     string       `json:"category"`
	Region       string       `json:"region"`
	Version      string       `json:"version"`
	Ingredients  []Ingredient `json:"ingredients"`
	BaseRecipe   string       `json:"baseRecipe,omitempty"`
	Character    string       `json:"character,omitempty"`
	OutputAmount int64        `json:"outputAmount"`
	Source       string       `json:"source,omitempty"`
	Note         string       `json:"note,omitempty"`
}

// StockRecord 保留扫描分类，防止成品和同名原料混用。
type StockRecord struct {
	Name     string
	Category string
	Quantity int64
}

// Snapshot 包含账户内真实扫描块的时间和内容标识，空扫描仍有独立标识。
type Snapshot struct {
	ID   string `json:"id"`
	Time string `json:"time"`
}

// TargetSetting 的空目标继承全局默认值，空启用状态默认为启用。
type TargetSetting struct {
	Target  *int64 `json:"target"`
	Enabled *bool  `json:"enabled"`
}

// MaterialParameter 的空值表示未配置，显式零价格和零日获取量有独立含义。
type MaterialParameter struct {
	Price  *float64 `json:"price"`
	Daily  *float64 `json:"daily"`
	Method string   `json:"method"`
	Region string   `json:"region"`
	Source string   `json:"source"`
}

// ProcessingRule 保存加工产量、原料与累计耗时；pending 规则停止继续折算。
type ProcessingRule struct {
	Name         string       `json:"name"`
	Ingredients  []Ingredient `json:"ingredients"`
	OutputAmount int64        `json:"outputAmount"`
	Minutes      *float64     `json:"minutes"`
	Status       string       `json:"status"`
	Source       string       `json:"source"`
	Note         string       `json:"note"`
}

// Plan 只保存用户计划，库存补录必须属于同一次扫描快照。
type Plan struct {
	DefaultTarget     int64                        `json:"defaultTarget"`
	Targets           map[string]TargetSetting     `json:"targets"`
	Inventory         map[string]int64             `json:"inventory"`
	InventorySnapshot string                       `json:"inventorySnapshot"`
	Materials         map[string]MaterialParameter `json:"materials"`
	Processing        map[string]ProcessingRule    `json:"processing"`
}

// ProgressItem 是独立品质的进度行，未知库存及依赖结果保持 null。
type ProgressItem struct {
	Key              string       `json:"key"`
	Name             string       `json:"name"`
	Kind             string       `json:"kind"`
	Quality          string       `json:"quality"`
	BaseRecipe       string       `json:"baseRecipe"`
	Character        string       `json:"character"`
	Rarity           int          `json:"rarity"`
	Category         string       `json:"category"`
	Region           string       `json:"region"`
	Ingredients      []Ingredient `json:"ingredients"`
	OutputAmount     int64        `json:"outputAmount"`
	Enabled          bool         `json:"enabled"`
	Target           int64        `json:"target"`
	Inventory        *int64       `json:"inventory"`
	ScannedInventory *int64       `json:"scannedInventory"`
	InventorySource  string       `json:"inventorySource"`
	Remaining        *int64       `json:"remaining"`
	Completed        *int64       `json:"completed"`
	Progress         *float64     `json:"progress"`
	Note             string       `json:"note"`
}

// Summary 区分启用项、已知项和未知项；未知项存在时同时提供已知项进度。
type Summary struct {
	Enabled       int      `json:"enabled"`
	Known         int      `json:"known"`
	Unknown       int      `json:"unknown"`
	Achieved      int      `json:"achieved"`
	Target        int64    `json:"target"`
	Completed     int64    `json:"completed"`
	Remaining     int64    `json:"remaining"`
	Progress      *float64 `json:"progress"`
	KnownProgress *float64 `json:"knownProgress"`
}

// Contribution 说明材料需求来自哪项成品或加工任务。
type Contribution struct {
	Name   string `json:"name"`
	Amount int64  `json:"amount"`
}

// MaterialNeed 同时展示已知需求和完整性，避免将部分需求误认为最终缺口。
type MaterialNeed struct {
	Key              string            `json:"key"`
	Name             string            `json:"name"`
	Direct           int64             `json:"direct"`
	Processing       int64             `json:"processing"`
	Demand           int64             `json:"demand"`
	Inventory        *int64            `json:"inventory"`
	ScannedInventory *int64            `json:"scannedInventory"`
	InventorySource  string            `json:"inventorySource"`
	Shortage         *int64            `json:"shortage"`
	Complete         bool              `json:"complete"`
	Reasons          []string          `json:"reasons"`
	Contributions    []Contribution    `json:"contributions"`
	IsProcessed      bool              `json:"isProcessed"`
	Batches          *int64            `json:"batches"`
	Cost             *float64          `json:"cost"`
	Days             *float64          `json:"days"`
	UnavailableDaily bool              `json:"unavailableDaily"`
	Minutes          *float64          `json:"minutes"`
	Parameter        MaterialParameter `json:"parameter"`
}

// Estimates 仅汇总已知价格与加工耗时，并明确标记未完整的数据。
type Estimates struct {
	KnownCost        float64 `json:"knownCost"`
	KnownMinutes     float64 `json:"knownMinutes"`
	ShortageKinds    int     `json:"shortageKinds"`
	UnknownInventory int     `json:"unknownInventory"`
	MissingPrices    int     `json:"missingPrices"`
	MissingMinutes   int     `json:"missingMinutes"`
	Incomplete       bool    `json:"incomplete"`
}

// Result 是计算引擎输出；账户、快照及版本由 HTTP 适配层补充。
type Result struct {
	Items     []ProgressItem `json:"items"`
	Dishes    Summary        `json:"dishes"`
	Potions   Summary        `json:"potions"`
	Materials []MaterialNeed `json:"materials"`
	Estimates Estimates      `json:"estimates"`
	Warnings  []string       `json:"warnings"`
}
