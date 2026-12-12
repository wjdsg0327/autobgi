package combatStrategy

// WeaponType 描述 BetterGI 角色资产中的武器类型。
type WeaponType string

const (
	WeaponSword    WeaponType = "单手剑"
	WeaponClaymore WeaponType = "双手剑"
	WeaponPolearm  WeaponType = "长柄武器"
	WeaponBow      WeaponType = "弓"
	WeaponCatalyst WeaponType = "法器"
)

// CombatAbility 描述角色画像中的特殊施法方式。
type CombatAbility struct {
	Command           string
	Trigger           string
	EnsureCast        bool
	UseOnly           bool
	SkipDefaultAttack bool
	RetrySeconds      float64
}

// CombatAttackPolicy 描述角色机制明确需要保留的普通攻击、重击或下落攻击。
type CombatAttackPolicy struct {
	AfterSkill   string
	AfterBurst   string
	Fallback     string
	EnergySource bool
}

// CombatRotationBranch 描述特殊角色在不同技能状态下采用的一条互斥轮转。
type CombatRotationBranch struct {
	Name    string
	Command string
	Trigger string
}

// CombatRotation 描述不能套用通用 E/Q/普攻逻辑的角色专属轮转。
type CombatRotation struct {
	Branches []CombatRotationBranch
}

// CombatProfile 描述万能策略需要了解的稳定角色特性。
type CombatProfile struct {
	Name     string
	Weapon   WeaponType
	Skill    *CombatAbility
	Shield   *CombatAbility
	Healing  *CombatAbility
	Attack   *CombatAttackPolicy
	Rotation *CombatRotation
}

var universalWeaponTypes = map[string]WeaponType{
	"旅行者": WeaponSword, "荧": WeaponSword, "空": WeaponSword, "神里绫华": WeaponSword,
	"琴": WeaponSword, "丽莎": WeaponCatalyst, "芭芭拉": WeaponCatalyst, "凯亚": WeaponSword,
	"迪卢克": WeaponClaymore, "雷泽": WeaponClaymore, "安柏": WeaponBow, "温迪": WeaponBow,
	"香菱": WeaponPolearm, "北斗": WeaponClaymore, "行秋": WeaponSword, "魈": WeaponPolearm,
	"凝光": WeaponCatalyst, "可莉": WeaponCatalyst, "钟离": WeaponPolearm, "菲谢尔": WeaponBow,
	"班尼特": WeaponSword, "达达利亚": WeaponBow, "诺艾尔": WeaponClaymore, "七七": WeaponSword,
	"重云": WeaponClaymore, "甘雨": WeaponBow, "阿贝多": WeaponSword, "迪奥娜": WeaponBow,
	"莫娜": WeaponCatalyst, "刻晴": WeaponSword, "砂糖": WeaponCatalyst, "辛焱": WeaponClaymore,
	"罗莎莉亚": WeaponPolearm, "胡桃": WeaponPolearm, "枫原万叶": WeaponSword, "烟绯": WeaponCatalyst,
	"宵宫": WeaponBow, "托马": WeaponPolearm, "优菈": WeaponClaymore, "雷电将军": WeaponPolearm,
	"早柚": WeaponClaymore, "珊瑚宫心海": WeaponCatalyst, "五郎": WeaponBow, "九条裟罗": WeaponBow,
	"荒泷一斗": WeaponClaymore, "八重神子": WeaponCatalyst, "鹿野院平藏": WeaponCatalyst, "夜兰": WeaponBow,
	"绮良良": WeaponSword, "埃洛伊": WeaponBow, "申鹤": WeaponPolearm, "云堇": WeaponPolearm,
	"久岐忍": WeaponSword, "神里绫人": WeaponSword, "柯莱": WeaponBow, "多莉": WeaponClaymore,
	"提纳里": WeaponBow, "妮露": WeaponSword, "赛诺": WeaponPolearm, "坎蒂丝": WeaponPolearm,
	"纳西妲": WeaponCatalyst, "莱依拉": WeaponSword, "流浪者": WeaponCatalyst, "珐露珊": WeaponBow,
	"瑶瑶": WeaponPolearm, "艾尔海森": WeaponSword, "迪希雅": WeaponClaymore, "米卡": WeaponPolearm,
	"卡维": WeaponClaymore, "白术": WeaponCatalyst, "琳妮特": WeaponSword, "林尼": WeaponBow,
	"菲米尼": WeaponClaymore, "莱欧斯利": WeaponCatalyst, "那维莱特": WeaponCatalyst, "夏洛蒂": WeaponCatalyst,
	"芙宁娜": WeaponSword, "夏沃蕾": WeaponPolearm, "娜维娅": WeaponClaymore, "嘉明": WeaponClaymore,
	"闲云": WeaponCatalyst, "千织": WeaponSword, "希格雯": WeaponBow, "阿蕾奇诺": WeaponPolearm,
	"赛索斯": WeaponBow, "克洛琳德": WeaponSword, "艾梅莉埃": WeaponPolearm, "卡齐娜": WeaponPolearm,
	"基尼奇": WeaponClaymore, "玛拉妮": WeaponCatalyst, "希诺宁": WeaponSword, "恰斯卡": WeaponBow,
	"欧洛伦": WeaponBow, "玛薇卡": WeaponClaymore, "茜特菈莉": WeaponCatalyst, "蓝砚": WeaponCatalyst,
	"梦见月瑞希": WeaponCatalyst, "伊安珊": WeaponPolearm, "瓦雷莎": WeaponCatalyst, "爱可菲": WeaponPolearm,
	"伊法": WeaponCatalyst, "丝柯克": WeaponSword, "塔利雅": WeaponSword, "伊涅芙": WeaponPolearm,
	"菈乌玛": WeaponCatalyst, "菲林斯": WeaponPolearm, "爱诺": WeaponClaymore, "奈芙尔": WeaponCatalyst,
	"杜林": WeaponSword, "雅珂达": WeaponBow, "哥伦比娅": WeaponCatalyst, "兹白": WeaponSword,
	"叶洛亚": WeaponPolearm, "法尔伽": WeaponClaymore, "莉奈娅": WeaponBow, "洛恩": WeaponPolearm,
	"尼可": WeaponCatalyst, "布伦妮": WeaponCatalyst, "桑多涅": WeaponClaymore, "阿罗夏": WeaponPolearm,
	"奥黛塔": WeaponSword,
}

// 这些技能可以稳定建立持续护盾，必须在普通轮转之前优先释放。
var universalShieldAbilities = map[string]CombatAbility{
	"钟离":   {Command: "e(hold)", Trigger: "e-ready()", EnsureCast: true},
	"迪奥娜":  {Command: "e(hold)", Trigger: "e-ready()", EnsureCast: true},
	"诺艾尔":  {Command: "e", Trigger: "e-ready()", EnsureCast: true},
	"辛焱":   {Command: "e", Trigger: "e-ready()", EnsureCast: true},
	"托马":   {Command: "e", Trigger: "e-ready()", EnsureCast: true},
	"绮良良":  {Command: "e", Trigger: "e-ready()", EnsureCast: true},
	"莱依拉":  {Command: "e", Trigger: "e-ready()", EnsureCast: true},
	"白术":   {Command: "q,wait(0.1),ready", Trigger: "q-ready()"},
	"茜特菈莉": {Command: "e,attack(0.3)", Trigger: "e-ready()", EnsureCast: true},
	"蓝砚":   {Command: "e", Trigger: "e-ready()", EnsureCast: true},
	"塔利雅":  {Command: "q,wait(0.1),ready", Trigger: "q-ready()"},
	"尼可":   {Command: "e,attack(0.1)", Trigger: "e-ready()", EnsureCast: true},
}

// 这些角色的 E/Q 具有稳定治疗用途，统一放在普通输出之后、结束检测之前执行。
var universalHealingAbilities = map[string]CombatAbility{
	"琴":     {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"芭芭拉":   {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"班尼特":   {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"七七":    {Command: "e", Trigger: "e-ready()", EnsureCast: true, UseOnly: true},
	"迪奥娜":   {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"早柚":    {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"珊瑚宫心海": {Command: "e", Trigger: "e-ready()", EnsureCast: true, UseOnly: true},
	"久岐忍":   {Command: "e", Trigger: "e-ready()", EnsureCast: true, UseOnly: true},
	"多莉":    {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"瑶瑶":    {Command: "e", Trigger: "e-ready()", EnsureCast: true, UseOnly: true},
	"白术":    {Command: "e", Trigger: "e-ready()", EnsureCast: true, UseOnly: true},
	"米卡":    {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"夏洛蒂":   {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"夏沃蕾":   {Command: "e", Trigger: "e-ready()", EnsureCast: true, UseOnly: true},
	"闲云":    {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"希格雯":   {Command: "e(hold)", Trigger: "e-ready()", EnsureCast: true, UseOnly: true},
	"希诺宁":   {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"梦见月瑞希": {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"爱可菲":   {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"伊法":    {Command: "e,attack(1),wait(0.1)", Trigger: "e-ready()", EnsureCast: true, UseOnly: true},
	"雅珂达":   {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
	"莉奈娅":   {Command: "q,wait(0.1),ready", Trigger: "q-ready()", UseOnly: true},
}

// 这些 E 负责后台召唤、持续领域、关键辅助状态或专属连段，漏放后不得继续本轮。
var universalSkillAbilities = map[string]CombatAbility{
	// 旅行者的元素形态无法由 BetterGI JSON 条件可靠区分，统一使用不会误触长按形态的短 E。
	"旅行者":   {Command: "e", EnsureCast: true},
	"荧":     {Command: "e", EnsureCast: true},
	"空":     {Command: "e", EnsureCast: true},
	"丽莎":    {Command: "e(hold)", EnsureCast: true},
	"凯亚":    {Command: "e", EnsureCast: true},
	"安柏":    {Command: "e,wait(0.3),charge(1.3)", EnsureCast: true, SkipDefaultAttack: true},
	"温迪":    {Command: "e,wait(0.4),attack(0.2)", EnsureCast: true, SkipDefaultAttack: true},
	"迪卢克":   {Command: "e,attack(0.7),e,attack(0.7),e,attack(0.8)", EnsureCast: true, SkipDefaultAttack: true},
	"重云":    {Command: "e", EnsureCast: true},
	"砂糖":    {Command: "e,attack(0.3)", EnsureCast: true, SkipDefaultAttack: true},
	"罗莎莉亚":  {Command: "e", EnsureCast: true},
	"香菱":    {Command: "e", EnsureCast: true},
	"芭芭拉":   {Command: "e", EnsureCast: true},
	"莫娜":    {Command: "e", EnsureCast: true},
	"刻晴":    {Command: "e,wait(0.3),e,attack(1.2)", EnsureCast: true, SkipDefaultAttack: true},
	"雷电将军":  {Command: "e", EnsureCast: true},
	"阿贝多":   {Command: "e", EnsureCast: true},
	"枫原万叶":  {Command: "e(hold)", EnsureCast: true},
	"鹿野院平藏": {Command: "e(hold),attack(0.5)", EnsureCast: true, SkipDefaultAttack: true},
	"埃洛伊":   {Command: "e", EnsureCast: true},
	"云堇":    {Command: "e(hold),attack(0.2)", EnsureCast: true, SkipDefaultAttack: true},
	"五郎":    {Command: "e", EnsureCast: true},
	"九条裟罗":  {Command: "e,wait(0.35),charge(0.8)", EnsureCast: true, SkipDefaultAttack: true},
	"申鹤":    {Command: "e", EnsureCast: true},
	"柯莱":    {Command: "e", EnsureCast: true},
	"妮露":    {Command: "e,e,e", EnsureCast: true},
	"坎蒂丝":   {Command: "e(hold),attack(0.2)", EnsureCast: true, SkipDefaultAttack: true},
	"珐露珊":   {Command: "e,wait(0.35),charge(0.8)", EnsureCast: true, SkipDefaultAttack: true},
	"迪希雅":   {Command: "e", EnsureCast: true},
	"米卡":    {Command: "e", EnsureCast: true},
	"琳妮特":   {Command: "e,attack(0.5)", EnsureCast: true, SkipDefaultAttack: true},
	"芙宁娜":   {Command: "e,wait(0.2)", EnsureCast: true, RetrySeconds: 21},
	"娜维娅":   {Command: "e(hold),attack(1.2)", EnsureCast: true, SkipDefaultAttack: true},
	"闲云":    {Command: "e,wait(0.5),e,wait(0.5),e", EnsureCast: true},
	"千织":    {Command: "e,wait(0.2),e", EnsureCast: true, SkipDefaultAttack: true},
	"艾梅莉埃":  {Command: "e", EnsureCast: true},
	"卡齐娜":   {Command: "e", EnsureCast: true},
	"希诺宁":   {Command: "e", EnsureCast: true},
	"欧洛伦":   {Command: "e", EnsureCast: true},
	"梦见月瑞希": {Command: "e,wait(0.2),w(0.2),a(0.2),s(0.2),d(0.2)", EnsureCast: true, SkipDefaultAttack: true},
	"伊安珊":   {Command: "e,wait(0.5),s(0.4),click(middle),attack(0.3)", EnsureCast: true, SkipDefaultAttack: true},
	"瓦雷莎":   {Command: "e,attack(1.25),wait(0.45),e,attack(1.25)", EnsureCast: true, SkipDefaultAttack: true},
	"爱可菲":   {Command: "e", EnsureCast: true},
	"伊涅芙":   {Command: "e", EnsureCast: true, RetrySeconds: 17},
	"伊法":    {Command: "e,wait(0.4),charge(1),charge(1),charge(1)", EnsureCast: true, SkipDefaultAttack: true},
	"爱诺":    {Command: "e,wait(0.3)", EnsureCast: true, SkipDefaultAttack: true},
	"雅珂达":   {Command: "keydown(E),w(0.1),a(0.1),s(0.1),d(0.1),w(0.1),a(0.1),s(0.1),d(0.1),keyup(E),attack(0.2)", SkipDefaultAttack: true},
	"哥伦比娅":  {Command: "keydown(e),wait(0.3),keyup(e),attack(0.3)", EnsureCast: true, SkipDefaultAttack: true},
	"叶洛亚":   {Command: "e,attack(0.4)", EnsureCast: true, SkipDefaultAttack: true},
	"法尔伽":   {Command: "e,attack(0.2),e,attack(0.4)", EnsureCast: true, SkipDefaultAttack: true},
	"莉奈娅":   {Command: "attack(0.05),keydown(E),wait(0.05),attack(0.82),keyup(E),wait(1),check", EnsureCast: true, SkipDefaultAttack: true, RetrySeconds: 19},
	"阿罗夏":   {Command: "e", EnsureCast: true},
	"奥黛塔":   {Command: "e", EnsureCast: true},
}

// 只有角色机制确实依赖攻击时才保留；武器普攻的低概率白能量不作为默认回能手段。
var universalAttackPolicies = map[string]CombatAttackPolicy{
	// 攻击可直接恢复能量或产出元素微粒；复杂形态只保留获取首包能量所需的最短动作。
	"雷泽":   {AfterBurst: "attack(2)", EnergySource: true},
	"魈":    {AfterBurst: "jump,attack,wait(0.4),jump,attack", EnergySource: true},
	"凝光":   {AfterSkill: "attack(0.8)", AfterBurst: "charge(0.6)", EnergySource: true},
	"雷电将军": {AfterSkill: "attack,check,wait(0.3)", AfterBurst: "attack(5),check", EnergySource: true},
	"可莉":   {AfterSkill: "charge(0.5)", Fallback: "charge(0.5),check", EnergySource: true},
	"达达利亚": {AfterSkill: "attack(1.5)", EnergySource: true},
	"诺艾尔":  {AfterSkill: "attack(0.8)", AfterBurst: "attack(2)", EnergySource: true},
	"甘雨":   {AfterSkill: "charge(1.5)", Fallback: "charge(1.5),check", EnergySource: true},
	"胡桃":   {AfterSkill: "charge(0.5),dash(0.1)", EnergySource: true},
	"烟绯":   {AfterSkill: "charge(0.6)", AfterBurst: "charge(0.6)", EnergySource: true},
	"宵宫":   {AfterSkill: "attack(4)", EnergySource: true},
	"优菈":   {AfterBurst: "attack(2)", EnergySource: true},
	"神里绫人": {AfterSkill: "attack(1.5)", EnergySource: true},
	"荒泷一斗": {AfterBurst: "attack(2)", EnergySource: true},
	"妮露":   {EnergySource: true},
	"赛诺":   {AfterBurst: "attack(2)", EnergySource: true},
	"流浪者":  {AfterSkill: "attack(2)", EnergySource: true},
	"艾尔海森": {AfterSkill: "charge(0.5),attack(1)", EnergySource: true},
	"迪希雅":  {AfterSkill: "attack(0.3),e", EnergySource: true},
	"卡维":   {AfterBurst: "attack(1.5)", EnergySource: true},
	"林尼":   {AfterSkill: "charge(1.5)", Fallback: "charge(1.5),check", EnergySource: true},
	"菲米尼":  {AfterSkill: "attack(1),e", EnergySource: true},
	"莱欧斯利": {AfterSkill: "attack(2)", EnergySource: true},
	"赛索斯":  {AfterSkill: "charge(1.5)", AfterBurst: "attack(2)", EnergySource: true},
	"克洛琳德": {AfterSkill: "attack(1),e", EnergySource: true},
	"玛拉妮":  {AfterSkill: "attack(1)", EnergySource: true},
	"基尼奇":  {AfterSkill: "wait(0.4),attack(2),e", EnergySource: true},
	"恰斯卡":  {AfterSkill: "wait(0.5),charge(2.3)", EnergySource: true},
	"伊法":   {EnergySource: true},
	"丝柯克":  {AfterSkill: "wait(0.15),charge(0.3),attack(1)", EnergySource: true},
	"洛恩":   {AfterSkill: "attack(1)", EnergySource: true},
	"爱诺":   {AfterBurst: "attack"},

	// 攻击用于触发全队治疗，不标记为攻击回能。
	"芭芭拉":   {AfterSkill: "attack(0.6)"},
	"七七":    {AfterSkill: "attack(0.6)"},
	"珊瑚宫心海": {AfterBurst: "attack(0.8)"},

	// 元素爆发需要由普攻触发协同攻击；只打一次短普攻即可触发，不把后台角色变成站场输出。
	"北斗": {AfterBurst: "attack(0.4)"},
	"行秋": {AfterBurst: "attack(0.4)"},
	"夜兰": {AfterBurst: "attack(0.4)"},
	"托马": {AfterBurst: "attack(0.4)"},

	// E 后的攻击用于完成快速重击或下落攻击机制，本身不作为回能依据。
	"提纳里":  {AfterSkill: "charge(0.6),charge(0.6),charge(0.6)"},
	"枫原万叶": {AfterSkill: "wait(0.5),attack,wait(0.3)"},
	"嘉明":   {AfterSkill: "wait(0.8),attack,wait(0.3)"},
	"闲云":   {AfterSkill: "attack,wait(0.5)"},
	"希诺宁":  {AfterSkill: "attack(0.7)"},
}

// 梦见月瑞希参考策略中的爆发动作，保留参考文件的 q 后 ready 顺序。
const mizukiReferenceBurstCommand = "q,ready"

// 梦见月瑞希参考策略中的战技动作，保留长按 E 后立即结束检测的顺序。
const mizukiReferenceSkillCommand = "e(hold),check"

// MizukiReferenceRotationHint 返回供 AI 生成策略使用的梦见月瑞希参考动作。
func MizukiReferenceRotationHint() string {
	return "梦见月瑞希默认参考轮转：元素爆发动作 `q,ready`，条件为 `q-ready(梦见月瑞希)`；随后元素战技动作 `e(hold),check`，条件为 `e-ready(梦见月瑞希)`。这是从参考文件提取的独立 Q→E 顺序；用户明确指定其他打法时以用户要求为准，并在 warnings 说明差异。参考文件其他动作中的未知角色、专属索引和条件不属于梦见月瑞希参考，不应复制。"
}

// MizukiReferenceBurstCommand 返回梦见月瑞希参考文件中的爆发动作。
func MizukiReferenceBurstCommand() string {
	return mizukiReferenceBurstCommand
}

// MizukiReferenceSkillCommand 返回梦见月瑞希参考文件中的战技动作。
func MizukiReferenceSkillCommand() string {
	return mizukiReferenceSkillCommand
}

// 玛薇卡参考策略中的单段三重闪，保留鼠标左右键、空格取消和短攻击收尾顺序。
const mavuikaReferenceDashSequence = "mousedown(left),wait(0.18),mousedown(right),wait(0.2),mouseup(right),wait(0.03),mouseup(left),wait(0.03),mousedown(left),wait(0.15),mousedown(right),wait(0.1),mouseup(right),wait(0.05),mouseup(left),wait(0.05),mouseup(left),wait(0.05),mouseup(left),wait(0.05),mouseup(left),wait(0.05),keydown(space),wait(0.1),keyup(space),attack(0.2)"

// 玛薇卡参考策略中的 Q 后长轴，清理原始 JSON 多余的空指令分隔符后保留三段闪避输出。
const mavuikaReferenceBurstCommand = "attack(0.08),q,wait(0.1),ready,wait(0.2),mousedown(left),wait(0.265),mouseup(left),wait(0.05)," + mavuikaReferenceDashSequence + ",wait(0.7)," + mavuikaReferenceDashSequence + ",wait(0.7)," + mavuikaReferenceDashSequence + ",check,wait(0.3)"

// MavuikaReferenceRotationHint 返回供 AI 生成策略使用的玛薇卡硬性参考动作。
func MavuikaReferenceRotationHint() string {
	return "玛薇卡默认参考长轴（用户明确指定其他打法时以用户要求为准，并在 warnings 说明差异）：独立战技动作 `e`；爆发动作 `attack(0.08),q,wait(0.1),ready` 后，依次执行三段鼠标左右键闪避，每段最后使用 `keydown(space),wait(0.1),keyup(space),attack(0.2)`，段间等待 `wait(0.7)`，所有按键释放后追加 `check`。内置清理了参考 JSON 中的空指令分隔符，不得退回普通 E/Q/普攻模板。参考完整 Q 长轴：" + mavuikaReferenceBurstCommand
}

// MavuikaReferenceBurstCommand 返回清理后的玛薇卡 Q 后三重闪完整动作，供生成器和校验复用。
func MavuikaReferenceBurstCommand() string {
	return mavuikaReferenceBurstCommand
}

// 这些角色具有形态切换或长蓄力机制，不能使用普通角色的 E/Q/普攻短轮转。
var universalSpecialRotations = map[string]CombatRotation{
	"神里绫华": {Branches: []CombatRotationBranch{
		{
			Name:    "冰附魔-EQ",
			Trigger: "e-ready() && q-ready()",
			Command: "dash,wait(0.2),e,charge(0.9),check,wait(0.2),q,wait(0.1),ready,check",
		},
		{
			Name:    "冰附魔-E",
			Trigger: "e-ready()",
			Command: "dash,wait(0.2),e,charge(0.9),check",
		},
		{
			Name:    "冰附魔-Q",
			Trigger: "q-ready()",
			Command: "dash,wait(0.2),q,wait(0.1),ready,charge(0.9),check",
		},
		{
			Name:    "冰附魔短打",
			Trigger: "true",
			Command: "dash,wait(0.2),attack(0.8),check",
		},
	}},
	"菲谢尔": {Branches: []CombatRotationBranch{
		{
			Name:    "召唤奥兹-E",
			Trigger: "e-ready()",
			Command: "e,wait(0.3),check",
		},
		{
			Name:    "幻夜续召-Q",
			Trigger: "q-ready() && (count(菲谢尔-召唤奥兹-E) = 0 || since(菲谢尔-召唤奥兹-E) > 9)",
			Command: "q,wait(0.1),ready,check",
		},
		{
			Name:    "奥兹在场换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"魈": {Branches: []CombatRotationBranch{
		{
			Name:    "双风轮爆发下落",
			Trigger: "e-ready() && q-ready()",
			Command: "e,e,check,q,wait(0.1),ready,jump,attack,wait(0.45),check,jump,attack,wait(0.45),check,jump,attack,wait(0.45),check",
		},
		{
			Name:    "风轮两立-E",
			Trigger: "e-ready()",
			Command: "e,e,attack(0.3),check",
		},
		{
			Name:    "爆发下落-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,jump,attack,wait(0.45),check,jump,attack,wait(0.45),check,jump,attack,wait(0.45),check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"甘雨": {Branches: []CombatRotationBranch{
		{
			Name:    "冰莲爆发重击",
			Trigger: "e-ready() && q-ready()",
			Command: "e,check,q,wait(0.1),ready,charge(2),check",
		},
		{
			Name:    "冰莲重击-E",
			Trigger: "e-ready()",
			Command: "e,charge(2),check",
		},
		{
			Name:    "爆发重击-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,charge(2),check",
		},
		{
			Name:    "霜华矢换人",
			Trigger: "true",
			Command: "charge(2),check",
		},
	}},
	"优菈": {Branches: []CombatRotationBranch{
		{
			Name:    "光降之剑叠层",
			Trigger: "e-ready() && q-ready()",
			Command: "e,check,q,wait(0.1),ready,attack(2.2),e(hold),attack(2.2),check",
		},
		{
			Name:    "冰潮之涡-E",
			Trigger: "e-ready()",
			Command: "e,attack(0.8),check",
		},
		{
			Name:    "光降之剑-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,attack(5.2),check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"烟绯": {Branches: []CombatRotationBranch{
		{
			Name:    "丹火印重击-EQ",
			Trigger: "e-ready() && q-ready()",
			Command: "q,wait(0.1),ready,charge(0.7),check,e,charge(0.7),check,attack(1.3),charge(0.7),check",
		},
		{
			Name:    "丹火印重击-E",
			Trigger: "e-ready()",
			Command: "e,charge(0.7),check",
		},
		{
			Name:    "灼灼重击-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,charge(0.7),check,attack(1.3),charge(0.7),check",
		},
		{
			Name:    "重击换人",
			Trigger: "true",
			Command: "charge(0.7),check",
		},
	}},
	"荒泷一斗": {Branches: []CombatRotationBranch{
		{
			Name:    "最恶鬼王连斩",
			Trigger: "e-ready() && q-ready()",
			Command: "q,wait(0.1),ready,e,attack(1.6),charge(2.4),check",
		},
		{
			Name:    "阿丑-E",
			Trigger: "e-ready()",
			Command: "e,attack(0.8),check",
		},
		{
			Name:    "鬼王连斩-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,attack(1.6),charge(2.4),check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"八重神子": {Branches: []CombatRotationBranch{
		{
			Name:    "杀生樱爆发重置",
			Trigger: "e-ready() && q-ready()",
			Command: "s(0.1),e,wait(0.45),e,wait(0.55),w(0.3),e,check,wait(0.3),q,wait(0.1),ready,check,wait(0.3),s(0.1),e,wait(0.45),e,wait(0.55),w(0.3),e,check",
		},
		{
			Name:    "布置三杀生樱",
			Trigger: "e-ready()",
			Command: "s(0.1),e,wait(0.45),e,wait(0.55),w(0.3),e,check",
		},
		{
			Name:    "保留杀生樱换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"赛诺": {Branches: []CombatRotationBranch{
		{
			Name:    "启途誓使驻场",
			Trigger: "e-ready() && q-ready()",
			Command: "e,q,wait(0.1),ready,attack(2.4),e,check,attack(2.4),e,check",
		},
		{
			Name:    "秘仪律渊渡魂-E",
			Trigger: "e-ready()",
			Command: "e,attack(0.8),check",
		},
		{
			Name:    "爆发驻场-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,attack(2.4),e,check,attack(2.4),e,check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"林尼": {Branches: []CombatRotationBranch{
		{
			Name:    "隐具余数收束",
			Trigger: "e-ready() && q-ready()",
			Command: "charge(1.7),check,charge(1.7),check,q,wait(0.1),ready,e,check",
		},
		{
			Name:    "隐具余数-E",
			Trigger: "e-ready()",
			Command: "charge(1.7),check,charge(1.7),check,e,check",
		},
		{
			Name:    "大魔术-Q",
			Trigger: "q-ready()",
			Command: "charge(1.7),check,q,wait(0.1),ready,charge(1.7),check",
		},
		{
			Name:    "隐具魔术箭换人",
			Trigger: "true",
			Command: "charge(1.7),check",
		},
	}},
	"菲米尼": {Branches: []CombatRotationBranch{
		{
			Name:    "潜猎模式高压粉碎",
			Trigger: "e-ready() && q-ready()",
			Command: "q,wait(0.1),ready,e,attack(1.8),e,check,attack(1.2),e,check",
		},
		{
			Name:    "高压粉碎-E",
			Trigger: "e-ready()",
			Command: "e,attack(1.4),e,check",
		},
		{
			Name:    "潜猎模式-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,e,attack(1.8),e,check,attack(1.2),e,check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"阿蕾奇诺": {Branches: []CombatRotationBranch{
		{
			Name:    "施加血偿-E",
			Trigger: "e-ready()",
			Command: "e,check",
		},
		{
			Name:    "收取血偿站场",
			Trigger: "count(阿蕾奇诺-施加血偿-E) > 0 && since(阿蕾奇诺-施加血偿-E) > 5",
			Command: "charge(0.6),attack(3),check",
		},
		{
			Name:    "血偿未成熟换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"嘉明": {Branches: []CombatRotationBranch{
		{
			Name:    "爆发连续下落",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,wait(0.2),e,wait(0.8),attack,wait(0.4),check,e,wait(0.8),attack,wait(0.4),check,e,wait(0.8),attack,wait(0.4),check,e,wait(0.8),attack,wait(0.4),check",
		},
		{
			Name:    "战技下落-E",
			Trigger: "e-ready()",
			Command: "e,wait(0.8),attack,wait(0.4),check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"纳西妲": {Branches: []CombatRotationBranch{
		{
			Name:    "环扫标记-EQ",
			Trigger: "e-ready() && q-ready()",
			Command: "click(middle),keydown(e),wait(0.25),moveby(2100,0),wait(0.05),moveby(2100,0),wait(0.05),moveby(2100,-1100),wait(0.05),moveby(1300,-1800),wait(0.05),moveby(1300,-1800),keyup(e),wait(0.12),click(middle),check,wait(0.3),q,wait(0.1),ready,check",
		},
		{
			Name:    "环扫标记-E",
			Trigger: "e-ready()",
			Command: "click(middle),keydown(e),wait(0.25),moveby(2100,0),wait(0.05),moveby(2100,0),wait(0.05),moveby(2100,-1100),wait(0.05),moveby(1300,-1800),wait(0.05),moveby(1300,-1800),keyup(e),wait(0.12),click(middle),check",
		},
		{
			Name:    "直接爆发-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"梦见月瑞希": {Branches: []CombatRotationBranch{
		{
			Name:    "参考爆发-Q",
			Trigger: "q-ready(梦见月瑞希)",
			Command: mizukiReferenceBurstCommand,
		},
		{
			Name:    "参考长按战技-E",
			Trigger: "e-ready(梦见月瑞希)",
			Command: mizukiReferenceSkillCommand,
		},
	}},
	"玛薇卡": {Branches: []CombatRotationBranch{
		{
			Name:    "参考长轴-EQ三重闪",
			Trigger: "e-ready() && q-ready()",
			Command: "e,check,wait(0.2)," + mavuikaReferenceBurstCommand,
		},
		{
			Name:    "参考长轴-Q三重闪",
			Trigger: "q-ready()",
			Command: mavuikaReferenceBurstCommand,
		},
		{
			Name:    "参考战技-E",
			Trigger: "e-ready()",
			Command: "e,check",
		},
		{
			Name:    "技能未好普攻换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"那维莱特": {Branches: []CombatRotationBranch{
		{
			Name:    "双技能重击",
			Trigger: "e-ready() && q-ready()",
			Command: "wait(0.3),e,charge(3),check,wait(0.3),q,wait(0.2),ready,charge(3),check,wait(0.3),charge(3),check",
		},
		{
			Name:    "仅战技重击",
			Trigger: "e-ready()",
			Command: "wait(0.3),e,charge(3),check",
		},
		{
			Name:    "仅爆发重击",
			Trigger: "q-ready()",
			Command: "wait(0.3),q,wait(0.2),ready,charge(3),check,wait(0.3),charge(3),check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"杜林": {Branches: []CombatRotationBranch{
		{
			Name:    "常规-EQ",
			Trigger: "e-ready() && q-ready()",
			Command: "q,wait(0.1),ready,e,attack(0.2),check",
		},
		{
			Name:    "战技-E",
			Trigger: "e-ready()",
			Command: "e,attack(0.2),check",
		},
		{
			Name:    "爆发-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"菈乌玛": {Branches: []CombatRotationBranch{
		{
			Name:    "奈芙尔队短-E",
			Trigger: "in-party(奈芙尔) && e-ready()",
			Command: "e,attack(0.2),check",
		},
		{
			Name:    "长按战技-E",
			Trigger: "e-ready()",
			Command: "e(hold),attack(0.3),check",
		},
		{
			Name:    "直接爆发-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"菲林斯": {Branches: []CombatRotationBranch{
		{
			Name:    "双技能站场",
			Trigger: "e-ready() && q-ready()",
			Command: "e,wait(0.35),e,q,wait(0.1),ready,attack(2),check",
		},
		{
			Name:    "战技站场",
			Trigger: "e-ready()",
			Command: "e,wait(0.35),e,attack(2),check",
		},
		{
			Name:    "爆发站场",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,attack(2),check",
		},
		{
			Name:    "短打换人",
			Trigger: "true",
			Command: "attack(1),check",
		},
	}},
	"奈芙尔": {Branches: []CombatRotationBranch{
		{
			Name:    "双技能重击",
			Trigger: "e-ready() && q-ready()",
			Command: "e,charge(4),check,wait(0.3),e,charge(4),check,q,wait(0.1),ready,check",
		},
		{
			Name:    "战技重击",
			Trigger: "e-ready()",
			Command: "e,charge(4),check",
		},
		{
			Name:    "直接爆发-Q",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"兹白": {Branches: []CombatRotationBranch{
		{
			Name:    "双技能连段",
			Trigger: "e-ready() && q-ready()",
			Command: "e,attack(0.3),q,wait(0.1),ready,attack(2.6),check,e,attack(0.5),e,attack(0.8),check",
		},
		{
			Name:    "战技连段",
			Trigger: "e-ready()",
			Command: "e,attack(0.3),e,attack(0.5),e,attack(0.8),check",
		},
		{
			Name:    "爆发站场",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,attack(2.6),check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
	"桑多涅": {Branches: []CombatRotationBranch{
		{
			Name:    "双技能喷射",
			Trigger: "e-ready() && q-ready()",
			Command: "charge(3.8),e,wait(0.15),q,wait(0.2),ready,charge(3.8),e,charge(3.8),check",
		},
		{
			Name:    "战技喷射",
			Trigger: "e-ready()",
			Command: "charge(3.8),e,check",
		},
		{
			Name:    "爆发喷射",
			Trigger: "q-ready()",
			Command: "q,wait(0.2),ready,charge(3.8),check",
		},
		{
			Name:    "短喷换人",
			Trigger: "true",
			Command: "charge(2.7),check",
		},
	}},
	"布伦妮": {Branches: []CombatRotationBranch{
		{
			Name:    "双战技-EQE",
			Trigger: "e-ready() && q-ready()",
			Command: "e,check,q,wait(0.1),ready,wait(0.6),e,check",
		},
		{
			Name:    "战技-E",
			Trigger: "e-ready()",
			Command: "e,check",
		},
		{
			Name:    "爆发刷新-E",
			Trigger: "q-ready()",
			Command: "q,wait(0.1),ready,wait(0.6),e,check",
		},
		{
			Name:    "技能未好换人",
			Trigger: "true",
			Command: "attack,check",
		},
	}},
}

// UniversalCombatProfiles 返回按 BetterGI 标准角色顺序生成的战斗画像副本。
func UniversalCombatProfiles() []CombatProfile {
	names := UniversalCharacterNames()
	profiles := make([]CombatProfile, 0, len(names))
	for _, name := range names {
		profile := CombatProfile{
			Name:   name,
			Weapon: universalWeaponTypes[name],
		}
		if shield, exists := universalShieldAbilities[name]; exists {
			value := shield
			profile.Shield = &value
		}
		if healing, exists := universalHealingAbilities[name]; exists {
			value := healing
			profile.Healing = &value
		}
		if skill, exists := universalSkillAbilities[name]; exists {
			value := skill
			profile.Skill = &value
		}
		if attack, exists := universalAttackPolicies[name]; exists {
			value := attack
			profile.Attack = &value
		}
		if rotation, exists := universalSpecialRotations[name]; exists {
			value := rotation
			value.Branches = append([]CombatRotationBranch(nil), rotation.Branches...)
			profile.Rotation = &value
		}
		profiles = append(profiles, profile)
	}
	return profiles
}

// UniversalCombatProfileStats 返回前端展示万能策略能力所需的动态统计。
func UniversalCombatProfileStats() map[string]int {
	stats := map[string]int{
		"shieldCount":          0,
		"healerCount":          0,
		"claymoreCount":        0,
		"attackProfileCount":   0,
		"energyAttackCount":    0,
		"specialRotationCount": 0,
	}
	for _, profile := range UniversalCombatProfiles() {
		if profile.Shield != nil {
			stats["shieldCount"]++
		}
		if profile.Healing != nil {
			stats["healerCount"]++
		}
		if profile.Weapon == WeaponClaymore {
			stats["claymoreCount"]++
		}
		if profile.Attack != nil {
			stats["attackProfileCount"]++
			if profile.Attack.EnergySource {
				stats["energyAttackCount"]++
			}
		}
		if profile.Rotation != nil {
			stats["specialRotationCount"]++
		}
	}
	return stats
}
