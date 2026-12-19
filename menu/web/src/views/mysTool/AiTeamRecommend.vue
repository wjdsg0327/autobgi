<template>
  <!-- 推荐工作台使用左侧配置、右侧预览与结果的双栏结构。 -->
  <section class="ai-team-recommend" aria-label="AI 推荐队伍">
    <!-- 顶部品牌区展示页面目的和当前数据源状态。 -->
    <header class="recommend-topbar">
      <div class="recommend-brand">
        <span class="recommend-eyebrow">ABGI · AI WORKBENCH</span>
        <h2>AI 推荐队伍</h2>
        <p>从角色面板和战斗目标出发，生成可执行的四人队伍方案。</p>
      </div>
      <div class="recommend-topbar-meta">
        <span class="recommend-session-note">当前页面会话保留结果</span>
        <span class="recommend-source-badge" :class="`recommend-source-badge--${sourceStatusTone}`">
          <i></i>{{ sourceStatusText }}
        </span>
      </div>
    </header>

    <!-- 左栏负责所有数据源、筛选条件和推荐操作。 -->
    <div class="recommend-workbench">
      <aside class="recommend-config-panel">
        <div class="recommend-panel-heading">
          <div>
            <span class="recommend-section-label">CONFIGURATION</span>
            <h3>推荐配置</h3>
          </div>
          <span class="recommend-count-badge">{{ currentRoleCount }} 名角色</span>
        </div>

        <!-- 数据源切换始终由用户手动完成，不在失败时自动切换。 -->
        <div class="recommend-source-switcher">
          <span class="recommend-field-label">数据源</span>
          <a-radio-group v-model:value="source" button-style="solid" :disabled="recommending" class="recommend-source-tabs">
            <a-radio-button value="moongazer">望月</a-radio-button>
            <a-radio-button value="mys">米游社</a-radio-button>
          </a-radio-group>
          <a-button class="recommend-refresh-button" size="small" :loading="sourceLoading" :disabled="recommending" @click="refreshDataSource">
            刷新数据源
          </a-button>
        </div>

        <!-- 望月配置和快照选择使用接口原始响应的真实字段。 -->
        <div v-if="source === 'moongazer'" class="recommend-source-fields">
          <a-alert
            v-if="moongazerConfigured === false"
            class="recommend-inline-alert"
            type="warning"
            show-icon
            message="尚未配置望月项目目录"
            description="请先配置项目目录并完成同步。"
          >
            <template #action><a-button size="small" type="primary" @click="goMoongazer">前往望月</a-button></template>
          </a-alert>
          <a-alert v-else-if="awaitingDatabase" class="recommend-inline-alert" type="warning" show-icon message="望月尚未建库" description="请启动望月并完成首次同步后刷新数据源。" />
          <div class="recommend-field-grid">
            <label class="recommend-field">
              <span>望月 UID</span>
              <a-select
                v-model:value="moongazerUid"
                show-search
                allow-clear
                popup-class-name="recommend-dark-popup"
                :loading="moongazerLoading"
                :disabled="moongazerLoading || !moongazerUidOptions.length"
                :options="moongazerUidOptions"
                placeholder="选择账号 UID"
                @change="changeMoongazerUid"
              />
            </label>
            <label class="recommend-field">
              <span>快照</span>
              <a-select
                v-model:value="snapshotId"
                popup-class-name="recommend-dark-popup"
                :loading="moongazerLoading"
                :disabled="moongazerLoading || !moongazerUid"
                :options="snapshotOptions"
                placeholder="默认使用最新快照"
                @change="changeSnapshot"
              />
            </label>
          </div>
          <p class="recommend-field-note">选择“最新快照”时会向后端发送 <code>null</code>。</p>
        </div>

        <!-- 米游社选择器只确定账号身份，角色面板由当前页单独读取。 -->
        <div v-else class="recommend-source-fields">
          <MysAccountRoleSelector v-model="mysSelection" @change="changeMysSelection" @manage="goMysAccounts" />
          <p class="recommend-field-note">选择角色后，会读取该账号本地角色面板缓存作为候选池。</p>
        </div>

        <!-- 用户目标、快捷场景和角色约束集中在同一配置区。 -->
        <div class="recommend-form-stack">
          <label class="recommend-field">
            <span>自定义要求</span>
            <a-textarea
              v-model:value="prompt"
              :maxlength="2000"
              :auto-size="{ minRows: 4, maxRows: 7 }"
              placeholder="例如：优先稳定循环，先开护盾和后台技能，再让主 C 输出。"
            />
          </label>
          <div class="recommend-quick-scenes">
            <span class="recommend-field-caption">快捷场景</span>
            <button v-for="scene in quickScenes" :key="scene" type="button" class="recommend-chip" @click="applyScene(scene)">{{ scene }}</button>
          </div>
          <label class="recommend-field">
            <span>必选角色 <small>最多 3 个</small></span>
            <a-select
              v-model:value="mustInclude"
              mode="multiple"
              show-search
              allow-clear
              popup-class-name="recommend-dark-popup"
              :max-count="3"
              :options="mustIncludeOptions"
              :loading="characterRolesLoading"
              :disabled="characterRolesLoading || !characterOptions.length"
              :filter-option="filterCharacterOption"
              placeholder="可选，最多选择 3 个"
              @change="changeMustInclude"
            />
          </label>
          <label class="recommend-field">
            <span>排除角色</span>
            <a-select
              v-model:value="exclude"
              mode="multiple"
              show-search
              allow-clear
              popup-class-name="recommend-dark-popup"
              :options="excludeOptions"
              :loading="characterRolesLoading"
              :disabled="characterRolesLoading || !characterOptions.length"
              :filter-option="filterCharacterOption"
              placeholder="选择不希望出现的角色"
              @change="changeExclude"
            />
          </label>
          <div v-if="source === 'moongazer'" class="recommend-switch-field">
            <span><strong>仅使用未穿戴装备</strong><small>武器和圣遗物只从未穿戴库存筛选</small></span>
            <a-switch v-model:checked="unusedOnly" :disabled="recommending" />
          </div>
          <label class="recommend-field">
            <span>推荐数量</span>
            <a-select v-model:value="teamCount" popup-class-name="recommend-dark-popup" :disabled="recommending" :options="teamCountOptions" />
          </label>
        </div>

        <!-- 底部操作区提供推荐、取消和流式阶段反馈。 -->
        <div class="recommend-action-block">
          <div class="recommend-actions">
            <a-button type="primary" size="large" class="recommend-primary-button" :loading="recommending" :disabled="!canRecommend" @click="startRecommendation">
              开始推荐
            </a-button>
            <a-button v-if="recommending" danger size="large" @click="cancelRecommendation">取消</a-button>
          </div>
          <div v-if="recommending" class="recommend-stream-status" aria-live="polite">
            <div class="recommend-progress-track"><span></span></div>
            <span><a-spin size="small" />{{ progressMessage || "正在准备推荐请求…" }}</span>
          </div>
          <p v-else class="recommend-action-hint">数据源就绪后，AI 会根据当前角色池生成最多 3 套方案。</p>
        </div>

        <!-- 错误和警告放在配置栏底部，避免遮挡角色预览。 -->
        <a-alert v-if="loadError" class="recommend-inline-alert" type="error" show-icon :message="loadError" />
        <a-alert v-if="errorMessage" class="recommend-inline-alert" type="error" show-icon :message="errorMessage" />
        <a-alert v-if="warnings.length" class="recommend-inline-alert" type="warning" show-icon message="推荐结果提示">
          <template #description><ul class="recommend-warning-list"><li v-for="warning in warnings" :key="warning">{{ warning }}</li></ul></template>
        </a-alert>
      </aside>

      <!-- 右栏根据当前阶段展示空态、角色池、进度或推荐结果。 -->
      <main class="recommend-content-panel">
        <div v-if="!resultTeams.length && recommending" class="recommend-generating-state">
          <div class="recommend-orbit"><span></span><span></span><span></span></div>
          <span class="recommend-section-label">GENERATING TEAM</span>
          <h3>{{ progressStage || "正在分析角色池" }}</h3>
          <p>{{ progressMessage || "正在读取角色关系、装备可用性和循环条件…" }}</p>
          <div class="recommend-large-progress"><span></span></div>
        </div>

        <template v-else-if="!resultTeams.length">
          <!-- 空态引导和真实角色芯片并列，帮助用户验证数据读取是否成功。 -->
          <div class="recommend-empty-intro">
            <div class="recommend-empty-icon"><span>✦</span></div>
            <div>
              <span class="recommend-section-label">READY WHEN YOU ARE</span>
              <h3>从角色池开始组建队伍</h3>
              <p>先确认右侧角色已经读取，再设置必选角色和战斗目标，开始生成推荐方案。</p>
            </div>
          </div>
          <section class="recommend-roster-preview">
            <div class="recommend-roster-heading">
              <div><span class="recommend-section-label">CURRENT ROSTER</span><h3>已读取角色池</h3></div>
              <span class="recommend-roster-count">{{ currentRoleCount }} 位角色</span>
            </div>
            <div v-if="characterRolesLoading" class="recommend-roster-loading"><a-spin size="small" />正在同步角色面板…</div>
            <div v-else-if="characterOptions.length" class="recommend-roster-chips">
              <div v-for="role in activeCharacters" :key="role.name" class="recommend-roster-chip">
                <img v-if="role.icon" :src="role.icon" :alt="role.name" />
                <span v-else class="recommend-roster-avatar">{{ role.name.slice(0, 1) }}</span>
                <span class="recommend-roster-info"><strong>{{ role.name }}</strong><small>Lv.{{ role.level ?? "-" }} · 命座 {{ role.constellation ?? 0 }}</small></span>
                <i class="element-dot" :class="elementClass(role.element)"></i>
              </div>
            </div>
            <div v-else class="recommend-roster-empty">{{ rosterEmptyText }}</div>
          </section>
        </template>

        <!-- 结果区展示队伍成员、循环手法和望月装备建议。 -->
        <section v-else class="recommend-results">
          <div class="recommend-results-heading">
            <div><span class="recommend-section-label">LATEST RESULT</span><h3>推荐方案</h3></div>
            <span>{{ resultTeams.length }} 套候选 · UID {{ resultUid || "-" }}</span>
          </div>
          <article v-for="(team, teamIndex) in resultTeams" :key="team.id || teamIndex" class="recommend-team-card">
            <header class="recommend-team-head">
              <div><span class="recommend-team-index">方案 {{ teamIndex + 1 }}</span><h4>{{ team.name || `推荐队伍 ${teamIndex + 1}` }}</h4><p>{{ team.summary || "根据当前角色与装备组合生成的候选方案。" }}</p></div>
              <a-button type="primary" ghost @click="emitStrategy(team)">生成战斗策略</a-button>
            </header>
            <div class="recommend-members">
              <div v-for="member in team.members || []" :key="member.name" class="recommend-member-card">
                <div class="recommend-member-avatar">
                  <img v-if="member.icon" :src="member.icon" :alt="member.name" />
                  <span v-else>{{ String(member.name || "?").slice(0, 1) }}</span>
                </div>
                <div class="recommend-member-main">
                  <div class="recommend-member-title"><strong>{{ member.name || "未知角色" }}</strong><span class="element-badge" :class="elementClass(member.element)">{{ member.element || "未知" }}</span></div>
                  <div class="recommend-member-meta">命座 {{ member.constellation ?? 0 }} · Lv.{{ member.level ?? "-" }} · {{ member.role || "队伍成员" }}</div>
                  <div class="recommend-member-weapon">当前武器：{{ member.currentWeapon?.name || "未记录" }}<span v-if="member.currentWeapon?.level"> · Lv.{{ member.currentWeapon.level }} · R{{ member.currentWeapon.refinement ?? 0 }}</span></div>
                  <p>{{ member.reason || "该角色与队伍定位匹配。" }}</p>
                </div>
              </div>
            </div>
            <div v-if="team.rotation?.length" class="recommend-rotation">
              <div class="recommend-subheading"><span class="recommend-step-icon">↻</span><strong>循环手法</strong><span>{{ team.rotation.length }} 步</span></div>
              <ol><li v-for="(step, stepIndex) in team.rotation" :key="`${step}-${stepIndex}`"><span>{{ stepIndex + 1 }}</span>{{ step }}</li></ol>
            </div>
            <a-collapse v-if="source === 'moongazer' && teamHasEquipmentAdvice(team)" class="recommend-equipment-collapse" ghost>
              <a-collapse-panel key="equipment" header="装备更换建议">
                <section v-for="member in team.members || []" :key="`${team.id || teamIndex}-${member.name}`" class="recommend-equipment-member">
                  <h5>{{ member.name }}</h5>
                  <div v-if="member.weaponRecommendation" class="recommend-equipment-block">
                    <div class="recommend-equipment-block-head"><strong>武器建议</strong><span class="recommend-action-badge" :class="member.weaponRecommendation.action === 'keep' ? 'is-keep' : 'is-change'">{{ member.weaponRecommendation.action === 'keep' ? "保留" : "更换" }}</span></div>
                    <p>{{ member.weaponRecommendation.name || "未命名武器" }} · Lv.{{ member.weaponRecommendation.level ?? "-" }} · R{{ member.weaponRecommendation.refinement ?? 0 }}</p>
                    <div class="recommend-equipment-owner"><span class="recommend-owner-badge">{{ member.weaponRecommendation.unused ? "闲置" : "原持有人" }}</span>{{ equipmentOwnerLabel(member.weaponRecommendation) }}</div>
                    <small>{{ member.weaponRecommendation.reason || "暂无说明" }}</small>
                  </div>
                  <div v-if="member.artifactRecommendation" class="recommend-equipment-block">
                    <div class="recommend-equipment-block-head"><strong>圣遗物建议</strong><span class="recommend-action-badge is-change">更换</span></div>
                    <p>推荐套装：{{ (member.artifactRecommendation.targetSets || []).join("、") || "暂无" }}</p>
                    <p>主词条：{{ artifactMainStatsText(member.artifactRecommendation.mainStats) }}</p>
                    <small>{{ member.artifactRecommendation.reason || "暂无说明" }}</small>
                    <div v-if="member.artifactRecommendation.candidates?.length" class="recommend-artifact-list">
                      <div class="recommend-artifact-head"><span>部位 / 套装</span><span>主词条</span><span>评分</span><span>来源</span></div>
                      <div v-for="candidate in member.artifactRecommendation.candidates" :key="candidate.instanceId || `${candidate.slot}-${candidate.setName}`" class="recommend-artifact-row">
                        <span>{{ candidate.slot || "-" }} · {{ candidate.setName || "未知套装" }} · {{ candidate.rarity || "-" }}★ +{{ candidate.level ?? "-" }}</span>
                        <span>{{ candidate.mainStat || "-" }}</span><span>{{ candidate.score ?? "-" }}</span><span>{{ equipmentOwnerLabel(candidate) }}</span>
                      </div>
                    </div>
                  </div>
                </section>
              </a-collapse-panel>
            </a-collapse>
          </article>
        </section>
      </main>
    </div>
  </section>
</template>

<script setup>
// 推荐页只维护当前会话状态，不保存历史结果或推荐参数。
import { computed, onBeforeUnmount, ref, watch } from "vue";
import { useRouter } from "vue-router";
import { message } from "ant-design-vue";
import MysAccountRoleSelector from "@/components/mys-tool/MysAccountRoleSelector.vue";
import { apiMethods } from "@/utils/api";
import { api } from "@/utils/api/client";
import { fetchMoongazerRoster, streamTeamRecommendation } from "./aiTeamRecommendApi";

// 页面基础状态和推荐参数集中管理，便于切换数据源时清理上下文。
const emit = defineEmits(["generate-strategy"]);
const router = useRouter();
const source = ref("mys");
const prompt = ref("");
const mustInclude = ref([]);
const exclude = ref([]);
const unusedOnly = ref(false);
const teamCount = ref(3);
const teamCountOptions = [{ value: 2, label: "2 套" }, { value: 3, label: "3 套" }];
const quickScenes = ["深渊 12 层", "大世界探索", "低金平民", "优先稳定循环"];
const mysSelection = ref(null);
const mysRoles = ref([]);
const mysRolesLoading = ref(false);
const moongazerRoster = ref([]);
const moongazerRosterLoading = ref(false);
const moongazerConfigured = ref(null);
const awaitingDatabase = ref(false);
const moongazerSnapshots = ref([]);
const moongazerUid = ref("");
const snapshotId = ref(null);
const moongazerLoading = ref(false);
const loadError = ref("");
const errorMessage = ref("");
const warnings = ref([]);
const recommending = ref(false);
const progressStage = ref("");
const progressMessage = ref("");
const result = ref(null);
let requestSequence = 0;
let activeController = null;
let rosterSequence = 0;
let rosterController = null;
let strategyNonce = 0;
let disposed = false;

// 通用数组读取只用于望月快照和推荐结果，米游社角色走下面的严格字段解析。
const arrayFrom = (value, keys = []) => {
  if (Array.isArray(value)) return value;
  for (const key of keys) if (Array.isArray(value?.[key])) return value[key];
  return [];
};
const roleName = (role) => String(role?.name || "").trim();
const roleConstellation = (role) => role?.actived_constellation_num ?? role?.constellation ?? 0;
const normalizeRole = (role) => {
  const name = roleName(role);
  if (!name) return null;
  return {
    name,
    element: role?.element || "",
    level: role?.level ?? null,
    constellation: roleConstellation(role),
    icon: role?.icon || "",
  };
};
const normalizeRoles = (roles) => [...new Map(roles.map(normalizeRole).filter(Boolean).map((role) => [role.name, role])).values()];

// 米游社 raw_data 可能是 JSON 字符串，也可能已经是对象，兼容 list 和 avatars 两种缓存结构。
const parseMysRawData = (rawData) => {
  if (!rawData) return [];
  let value = rawData;
  if (typeof value === "string") {
    try { value = JSON.parse(value); } catch { return []; }
  }
  return arrayFrom(value, ["list", "avatars"]);
};

// 米游社只读取角色面板 avatars，严格禁止把 nickname 等账户字段当作角色名。
const extractMysRoles = (response) => {
  if (response?.status !== undefined && response.status !== "success") {
    throw new Error(response?.message || "读取米游社角色面板失败");
  }
  const payload = response?.status !== undefined ? response?.data : response;
  const avatars = arrayFrom(payload, ["avatars"]);
  const rawAvatars = avatars.length ? avatars : parseMysRawData(payload?.raw_data);
  return normalizeRoles(rawAvatars);
};

// 望月返回的角色清单允许顶层、data 或 characters 包装，最终仍统一成角色预览对象。
const extractMoongazerRoles = (response) => {
  const payload = response?.data && typeof response.data === "object" ? response.data : response;
  const roles = arrayFrom(payload, ["characters", "avatars", "roles", "list", "records", "items"]);
  return normalizeRoles(roles);
};
const snapshotKey = (snapshot) => snapshot?.id ?? snapshot?.snapshotId ?? snapshot?.snapshot_id ?? null;
const snapshotUid = (snapshot) => String(snapshot?.uid ?? snapshot?.gameUid ?? snapshot?.game_uid ?? snapshot?.accountUid ?? "").trim();
const snapshotTime = (snapshot) => snapshot?.createdAt || snapshot?.created_at || snapshot?.updatedAt || snapshot?.updated_at || snapshot?.time || "";
const snapshotLabel = (snapshot) => {
  const id = snapshotKey(snapshot);
  const time = snapshotTime(snapshot);
  return `${time ? new Date(time).toLocaleString() : "快照"}${id != null ? ` · #${id}` : ""}`;
};

// 角色和快照选项由当前数据源的真实数据实时派生。
const moongazerUidOptions = computed(() => {
  const values = new Set();
  moongazerSnapshots.value.forEach((item) => { if (snapshotUid(item)) values.add(snapshotUid(item)); });
  return [...values].map((uid) => ({ value: uid, label: `UID ${uid}` }));
});
const currentSnapshots = computed(() => moongazerSnapshots.value.filter((item) => !moongazerUid.value || !snapshotUid(item) || snapshotUid(item) === moongazerUid.value));
const snapshotOptions = computed(() => [{ value: null, label: "最新快照" }, ...currentSnapshots.value.filter((item) => snapshotKey(item) != null).map((item) => ({ value: snapshotKey(item), label: snapshotLabel(item) }))]);
const characterRecords = computed(() => source.value === "mys" ? mysRoles.value : moongazerRoster.value);
const characterOptions = computed(() => characterRecords.value.map((item) => ({ value: item.name, label: item.name })).filter((item) => item.value));
const characterRolesLoading = computed(() => source.value === "mys" ? mysRolesLoading.value : moongazerRosterLoading.value);
const sourceLoading = computed(() => source.value === "mys" ? mysRolesLoading.value : moongazerLoading.value || moongazerRosterLoading.value);
const currentRoleCount = computed(() => characterRecords.value.length);
const activeCharacters = computed(() => characterRecords.value.slice(0, 80));
const mustIncludeOptions = computed(() => characterOptions.value.filter((item) => !exclude.value.includes(item.value)));
const excludeOptions = computed(() => characterOptions.value.filter((item) => !mustInclude.value.includes(item.value)));
const canRecommend = computed(() => source.value === "moongazer"
  ? Boolean(moongazerUid.value) && moongazerConfigured.value === true
  : Boolean(mysSelection.value?.accountId && mysSelection.value?.uid && mysSelection.value?.region));
const resultTeams = computed(() => Array.isArray(result.value?.teams) ? result.value.teams.slice(0, 3) : []);
const resultUid = computed(() => result.value?.uid || (source.value === "moongazer" ? moongazerUid.value : mysSelection.value?.uid));
const sourceStatusTone = computed(() => {
  if (sourceLoading.value) return "loading";
  if (loadError.value && !/暂无角色|尚未建库/iu.test(loadError.value)) return "error";
  if (source.value === "moongazer" && moongazerConfigured.value !== true) return moongazerConfigured.value === false ? "empty" : "loading";
  if (currentRoleCount.value) return "ready";
  return "empty";
});
const sourceStatusText = computed(() => {
  if (sourceLoading.value) return "加载中";
  if (loadError.value && !/暂无角色|尚未建库/iu.test(loadError.value)) return "读取失败";
  if (source.value === "moongazer" && moongazerConfigured.value === false) return "未配置";
  if (currentRoleCount.value) return `已就绪 ${currentRoleCount.value} 名角色`;
  return source.value === "mys" && !mysSelection.value ? "待选择账号" : "暂无角色";
});
const rosterEmptyText = computed(() => {
  if (loadError.value) return loadError.value;
  if (source.value === "mys") return mysSelection.value ? "本地暂无角色面板缓存，请先在「角色面板」更新数据。" : "选择米游社角色后，这里会显示账号的角色池。";
  if (awaitingDatabase.value) return "望月尚未建库，请完成同步后刷新数据源。";
  if (moongazerConfigured.value === false) return "请先配置望月项目目录。";
  return "当前快照暂无角色数据，请同步望月后刷新数据源。";
});

// 将常见错误码转换为可执行的中文提示。
const errorGuidance = (error) => {
  const code = String(error?.code || error?.error_code || "");
  const known = {
    AI_NOT_CONFIGURED: "AI 服务尚未配置，请先在设置中完成 AI 服务配置。",
    AI_CONFIG_ERROR: "AI 服务配置无效，请先检查 AI 服务配置。",
    MOONGAZER_NOT_CONFIGURED: "尚未配置望月项目目录，请先前往望月页面完成配置。",
    SNAPSHOT_NOT_FOUND: "没有找到所选快照，请刷新望月快照列表后重试。",
    MYS_ROLE_NOT_FOUND: "没有找到该米游社角色的可用面板，请先在角色面板更新数据。",
    NETWORK_ERROR: "无法连接后端服务，请确认 ABGI 已启动。",
  };
  if (error?.name === "TypeError" || /failed to fetch|network error|fetch failed/iu.test(String(error?.message || ""))) return known.NETWORK_ERROR;
  return known[code] || String(error?.message || error?.error || "读取数据失败，请稍后重试。");
};

// 请求取消和选择清理确保旧账号或旧快照不会覆盖当前页面。
const abortRecommendation = () => { requestSequence += 1; activeController?.abort(); activeController = null; recommending.value = false; };
const abortMoongazerRoster = () => { rosterSequence += 1; rosterController?.abort(); rosterController = null; moongazerRosterLoading.value = false; };
const resetSelections = () => { mustInclude.value = []; exclude.value = []; };
const applyScene = (scene) => { prompt.value = prompt.value.trim() ? `${prompt.value.trim()}；${scene}` : scene; };
const filterCharacterOption = (input, option) => String(option?.label || option?.value || "").toLowerCase().includes(String(input || "").toLowerCase());
const changeMustInclude = (names) => { mustInclude.value = [...new Set((Array.isArray(names) ? names : []).map(String))].slice(0, 3); exclude.value = exclude.value.filter((name) => !mustInclude.value.includes(name)); };
const changeExclude = (names) => { exclude.value = [...new Set((Array.isArray(names) ? names : []).map(String))].filter((name) => !mustInclude.value.includes(name)); };
const goMysAccounts = () => router.push("/MysAccounts");
const goMoongazer = () => router.push("/Moongazer");

// 望月 UID 或快照变化后重新读取指定清单，快照空值交给后端选择最新记录。
const loadMoongazerRoster = async (uid = moongazerUid.value, selectedSnapshotId = snapshotId.value) => {
  abortMoongazerRoster();
  moongazerRoster.value = [];
  const normalizedUid = String(uid || "").trim();
  if (!normalizedUid) return;
  const sequence = ++rosterSequence;
  const controller = new AbortController();
  rosterController = controller;
  moongazerRosterLoading.value = true;
  try {
    const response = await fetchMoongazerRoster({ uid: normalizedUid, snapshotId: selectedSnapshotId == null ? null : Number(selectedSnapshotId), signal: controller.signal });
    if (sequence !== rosterSequence || disposed) return;
    moongazerRoster.value = extractMoongazerRoles(response);
    if (!moongazerRoster.value.length) loadError.value = "当前快照暂无角色数据，请同步望月后刷新数据源。";
  } catch (error) {
    if (sequence !== rosterSequence || error?.name === "AbortError" || disposed) return;
    loadError.value = errorGuidance(error);
  } finally {
    if (sequence === rosterSequence && !disposed) { moongazerRosterLoading.value = false; rosterController = null; }
  }
};

// 望月必须直接读取配置对象，并从快照响应的 data 数组取 UID 和快照。
const loadMoongazer = async () => {
  abortRecommendation();
  const sequence = ++requestSequence;
  moongazerLoading.value = true;
  loadError.value = "";
  awaitingDatabase.value = false;
  try {
    const cfg = await api.get("/api/moongazer/config");
    if (sequence !== requestSequence || disposed) return;
    moongazerConfigured.value = Boolean(String(cfg?.projectDir || "").trim());
    if (!moongazerConfigured.value) {
      abortMoongazerRoster(); moongazerRoster.value = []; moongazerSnapshots.value = []; moongazerUid.value = ""; snapshotId.value = null;
      return;
    }
    const snapResp = await api.get("/api/moongazer/snapshots");
    if (sequence !== requestSequence || disposed) return;
    awaitingDatabase.value = snapResp?.awaitingDatabase === true;
    moongazerSnapshots.value = Array.isArray(snapResp?.data) ? snapResp.data : [];
    if (awaitingDatabase.value) {
      abortMoongazerRoster(); moongazerRoster.value = []; moongazerUid.value = ""; snapshotId.value = null; loadError.value = "望月尚未建库，请启动望月并完成首次同步。"; return;
    }
    const firstUid = moongazerUidOptions.value[0]?.value || "";
    moongazerUid.value = moongazerUid.value && moongazerUidOptions.value.some((item) => item.value === moongazerUid.value) ? moongazerUid.value : firstUid;
    snapshotId.value = null;
    resetSelections();
    await loadMoongazerRoster(moongazerUid.value, snapshotId.value);
  } catch (error) {
    if (sequence !== requestSequence || disposed) return;
    moongazerConfigured.value = null;
    loadError.value = errorGuidance(error);
  } finally {
    if (sequence === requestSequence && !disposed) moongazerLoading.value = false;
  }
};

// 米游社读取角色面板接口，明确传递完整身份并从 avatars/raw_data 提取角色。
const changeMysSelection = async (selection) => {
  abortRecommendation();
  mysRoles.value = [];
  resetSelections();
  loadError.value = "";
  if (!selection?.accountId || !selection?.uid || !selection?.region) return;
  const sequence = ++requestSequence;
  mysRolesLoading.value = true;
  try {
    const response = await apiMethods.getMysCharacterInfo({ accountId: selection.accountId, uid: selection.uid, region: selection.region });
    if (sequence !== requestSequence || disposed) return;
    mysRoles.value = extractMysRoles(response);
    if (!mysRoles.value.length) loadError.value = "本地暂无角色面板缓存，请先在「角色面板」更新数据。";
  } catch (error) {
    if (sequence !== requestSequence || disposed) return;
    loadError.value = errorGuidance(error);
  } finally {
    if (sequence === requestSequence && !disposed) mysRolesLoading.value = false;
  }
};

// 手动刷新只重读当前选中的数据源，保持严格手动切换，不自动回退。
const refreshDataSource = () => {
  if (source.value === "moongazer") loadMoongazer();
  else if (mysSelection.value) changeMysSelection(mysSelection.value);
  else loadError.value = "请先选择米游社角色。";
};
const changeMoongazerUid = (uid) => { abortRecommendation(); abortMoongazerRoster(); moongazerUid.value = String(uid || ""); snapshotId.value = null; resetSelections(); loadMoongazerRoster(); };
const changeSnapshot = (id) => { abortRecommendation(); abortMoongazerRoster(); snapshotId.value = id == null ? null : id; resetSelections(); loadMoongazerRoster(moongazerUid.value, snapshotId.value); };

// 组装统一推荐请求，望月专属字段只在望月模式发送。
const buildPayload = () => ({
  source: source.value,
  moongazer: { uid: source.value === "moongazer" ? String(moongazerUid.value) : "", snapshotId: source.value === "moongazer" ? (snapshotId.value == null ? null : Number(snapshotId.value)) : null },
  mys: { accountId: source.value === "mys" ? mysSelection.value?.accountId : "", uid: source.value === "mys" ? String(mysSelection.value?.uid || "") : "", region: source.value === "mys" ? String(mysSelection.value?.region || "") : "" },
  prompt: prompt.value.trim(), mustInclude: [...mustInclude.value], exclude: [...exclude.value],
  ...(source.value === "moongazer" ? { unusedOnly: Boolean(unusedOnly.value) } : {}), teamCount: Number(teamCount.value) || 3,
});

// 通过 SSE 处理阶段进度、推荐结果和服务端警告。
const startRecommendation = async () => {
  if (!canRecommend.value || recommending.value) return;
  abortRecommendation();
  const sequence = ++requestSequence;
  activeController = new AbortController();
  recommending.value = true; errorMessage.value = ""; warnings.value = []; progressStage.value = "准备"; progressMessage.value = "正在提交推荐请求…";
  try {
    await streamTeamRecommendation(buildPayload(), { signal: activeController.signal, onEvent: (eventName, data) => {
      if (sequence !== requestSequence || disposed) return;
      if (eventName === "progress") { progressStage.value = String(data?.stage || "处理中"); progressMessage.value = String(data?.message || "正在分析角色与装备…"); }
      else if (eventName === "result") { result.value = data || null; warnings.value = Array.isArray(data?.warnings) ? data.warnings : []; }
      else if (eventName === "error") { const error = new Error(String(data?.message || "推荐失败")); error.code = data?.code; throw error; }
    } });
  } catch (error) {
    if (sequence !== requestSequence || error?.name === "AbortError" || disposed) return;
    errorMessage.value = errorGuidance(error);
  } finally {
    if (sequence === requestSequence && !disposed) { recommending.value = false; activeController = null; }
  }
};
const cancelRecommendation = () => { abortRecommendation(); progressMessage.value = "已取消本次推荐"; };
const teamHasEquipmentAdvice = (team) => (team?.members || []).some((member) => member?.weaponRecommendation || member?.artifactRecommendation);
const equipmentOwnerLabel = (item) => item?.unused ? "闲置" : (item?.fromCharacter ? `原持有人：${item.fromCharacter}` : "来源未知");
const artifactMainStatsText = (stats) => stats ? `沙漏 ${stats.sands || "-"} · 杯子 ${stats.goblet || "-"} · 头冠 ${stats.circlet || "-"}` : "暂无";
const elementClass = (element) => `element-${String(element || "unknown").toLowerCase().replace(/[^a-z0-9]/gu, "") || "unknown"}`;
const emitStrategy = (team) => {
  const characterNames = [...new Set((team?.members || []).map((member) => String(member?.name || "").trim()).filter(Boolean))].slice(0, 4);
  if (!characterNames.length) { message.warning("该方案没有可用角色，无法生成战斗策略"); return; }
  const uid = source.value === "moongazer" ? String(moongazerUid.value || "").trim() : String(mysSelection.value?.uid || "").trim();
  emit("generate-strategy", { team: characterNames, source: source.value === "moongazer" ? "moongazer" : "mys", uid, mysSelection: source.value === "mys" && mysSelection.value ? { ...mysSelection.value } : null, nonce: ++strategyNonce });
};

// 切换数据源时清理旧结果与旧角色，避免视觉上误把旧数据当成新来源。
watch(source, (value) => {
  abortRecommendation(); abortMoongazerRoster(); result.value = null; errorMessage.value = ""; warnings.value = []; loadError.value = ""; resetSelections();
  if (value === "moongazer") { mysRoles.value = []; loadMoongazer(); }
  else { moongazerRoster.value = []; if (mysSelection.value) changeMysSelection(mysSelection.value); }
}, { immediate: true });

// 页面离开时撤销所有请求，避免异步响应写入已卸载组件。
onBeforeUnmount(() => { disposed = true; abortRecommendation(); abortMoongazerRoster(); });
</script>

<style scoped>
/* 页面变量统一到 MysTool 的深色藏青外壳，并用蓝色作为唯一主强调色。 */
.ai-team-recommend {
  --recommend-bg: rgba(15, 23, 36, .88);
  --recommend-bg-soft: rgba(15, 23, 42, .72);
  --recommend-bg-deep: rgba(9, 15, 27, .62);
  --recommend-border: rgba(148, 163, 184, .16);
  --recommend-border-strong: rgba(148, 163, 184, .25);
  --recommend-text: #f1f5f9;
  --recommend-text-secondary: #94a3b8;
  --recommend-text-muted: #64748b;
  --recommend-blue: #3b82f6;
  --recommend-blue-light: #60a5fa;
  display: grid;
  gap: 18px;
  max-width: 1480px;
  margin: 0 auto;
  padding: clamp(16px, 2vw, 26px);
  border: 1px solid var(--recommend-border);
  border-radius: 16px;
  background: linear-gradient(145deg, rgba(15, 23, 36, .94), rgba(11, 18, 30, .84));
  box-shadow: 0 20px 60px rgba(2, 8, 23, .25);
  color: var(--recommend-text);
}

/* 顶部信息区保持紧凑，让页面标题和数据状态一眼可见。 */
.recommend-topbar, .recommend-panel-heading, .recommend-roster-heading, .recommend-results-heading, .recommend-team-head, .recommend-equipment-block-head { display: flex; align-items: flex-start; justify-content: space-between; gap: 16px; }
.recommend-brand h2, .recommend-panel-heading h3, .recommend-roster-heading h3, .recommend-results-heading h3, .recommend-team-head h4 { margin: 4px 0; color: var(--recommend-text); font-weight: 800; }
.recommend-brand h2 { font-size: clamp(22px, 2vw, 28px); letter-spacing: -.03em; }
.recommend-brand p, .recommend-team-head p, .recommend-empty-intro p { margin: 0; color: var(--recommend-text-secondary); font-size: 13px; line-height: 1.65; }
.recommend-eyebrow, .recommend-section-label { color: var(--recommend-blue-light); font-size: 10px; font-weight: 800; letter-spacing: .14em; }
.recommend-topbar-meta { display: grid; justify-items: end; gap: 9px; }
.recommend-session-note { color: var(--recommend-text-muted); font-size: 11px; }
.recommend-source-badge, .recommend-count-badge, .recommend-roster-count { display: inline-flex; align-items: center; gap: 7px; padding: 6px 10px; border: 1px solid var(--recommend-border); border-radius: 999px; background: rgba(15, 23, 42, .58); color: var(--recommend-text-secondary); font-size: 11px; white-space: nowrap; }
.recommend-source-badge i { width: 7px; height: 7px; border-radius: 50%; background: var(--recommend-text-muted); box-shadow: 0 0 0 3px rgba(100, 116, 139, .12); }
.recommend-source-badge--ready { color: #86efac; border-color: rgba(74, 222, 128, .22); }.recommend-source-badge--ready i { background: #4ade80; }.recommend-source-badge--loading { color: var(--recommend-blue-light); border-color: rgba(96, 165, 250, .25); }.recommend-source-badge--loading i { background: var(--recommend-blue-light); }.recommend-source-badge--empty { color: #fbbf24; border-color: rgba(251, 191, 36, .22); }.recommend-source-badge--empty i { background: #fbbf24; }.recommend-source-badge--error { color: #fca5a5; border-color: rgba(248, 113, 113, .24); }.recommend-source-badge--error i { background: #f87171; }

/* 左右工作台在桌面端保持清晰分栏，窄屏自动堆叠。 */
.recommend-workbench { display: grid; grid-template-columns: minmax(380px, 410px) minmax(0, 1fr); gap: 18px; align-items: start; }
.recommend-config-panel, .recommend-content-panel, .recommend-roster-preview, .recommend-team-card { border: 1px solid var(--recommend-border); border-radius: 14px; background: var(--recommend-bg); box-shadow: 0 12px 30px rgba(2, 8, 23, .14); }
.recommend-config-panel { display: grid; gap: 17px; padding: 18px; }
.recommend-content-panel { min-height: 620px; padding: clamp(18px, 2.4vw, 30px); }
.recommend-panel-heading { align-items: center; }.recommend-panel-heading h3, .recommend-roster-heading h3, .recommend-results-heading h3 { font-size: 18px; }.recommend-count-badge { color: var(--recommend-blue-light); }

/* 数据源切换和表单控件保持深色玻璃态层次。 */
.recommend-source-switcher { display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: 9px; align-items: center; padding-bottom: 16px; border-bottom: 1px solid var(--recommend-border); }.recommend-field-label, .recommend-field > span:first-child, .recommend-switch-field strong { color: #cbd5e1; font-size: 12px; font-weight: 700; }.recommend-source-tabs { min-width: 0; }.recommend-refresh-button { color: var(--recommend-text-secondary); }
.recommend-source-fields, .recommend-form-stack { display: grid; gap: 12px; }.recommend-field-grid { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: 10px; }.recommend-field { display: grid; gap: 7px; min-width: 0; }.recommend-field small { color: var(--recommend-text-muted); font-weight: 400; }.recommend-field-note, .recommend-action-hint { margin: 0; color: var(--recommend-text-muted); font-size: 11px; line-height: 1.6; }.recommend-field-note code { padding: 1px 5px; border: 1px solid var(--recommend-border); border-radius: 4px; background: rgba(59, 130, 246, .1); color: var(--recommend-blue-light); }
.recommend-quick-scenes { display: flex; flex-wrap: wrap; align-items: center; gap: 6px; }.recommend-field-caption { margin-right: 2px; color: var(--recommend-text-muted); font-size: 11px; }.recommend-chip { padding: 5px 9px; border: 1px solid rgba(96, 165, 250, .24); border-radius: 999px; background: rgba(37, 99, 235, .09); color: #93c5fd; cursor: pointer; font-size: 11px; transition: .2s ease; }.recommend-chip:hover { border-color: rgba(96, 165, 250, .5); background: rgba(37, 99, 235, .2); color: #dbeafe; }
.recommend-switch-field { display: flex; align-items: center; justify-content: space-between; gap: 12px; padding: 11px 12px; border: 1px solid var(--recommend-border); border-radius: 10px; background: var(--recommend-bg-soft); }.recommend-switch-field span { display: grid; gap: 3px; }.recommend-switch-field small { color: var(--recommend-text-muted); font-size: 10px; }

/* 操作按钮和流式进度区在左栏形成明确的提交锚点。 */
.recommend-action-block { display: grid; gap: 11px; margin-top: 2px; padding-top: 15px; border-top: 1px solid var(--recommend-border); }.recommend-actions { display: flex; flex-wrap: wrap; gap: 9px; }.recommend-primary-button { min-width: 136px; }.recommend-stream-status { display: grid; gap: 7px; color: var(--recommend-text-secondary); font-size: 11px; }.recommend-stream-status > span { display: inline-flex; align-items: center; gap: 7px; }.recommend-progress-track, .recommend-large-progress { overflow: hidden; height: 4px; border-radius: 999px; background: rgba(71, 85, 105, .35); }.recommend-progress-track span, .recommend-large-progress span { display: block; width: 44%; height: 100%; border-radius: inherit; background: linear-gradient(90deg, var(--recommend-blue), var(--recommend-blue-light)); animation: recommend-progress 1.6s ease-in-out infinite; }.recommend-inline-alert { margin: 0; }.recommend-warning-list { margin: 0; padding-left: 18px; }

/* 空态和角色预览采用轻量卡片，让真实读取结果成为右栏主视觉。 */
.recommend-empty-intro { display: flex; align-items: center; gap: 17px; min-height: 170px; padding: 25px; border: 1px solid rgba(96, 165, 250, .14); border-radius: 14px; background: radial-gradient(circle at 10% 10%, rgba(37, 99, 235, .2), transparent 40%), rgba(15, 23, 42, .44); }.recommend-empty-icon { display: grid; flex: 0 0 56px; width: 56px; height: 56px; place-items: center; border: 1px solid rgba(96, 165, 250, .32); border-radius: 17px; background: rgba(37, 99, 235, .14); color: var(--recommend-blue-light); font-size: 28px; box-shadow: 0 0 30px rgba(37, 99, 235, .16); }.recommend-roster-preview { display: grid; gap: 17px; margin-top: 18px; padding: 19px; background: rgba(15, 23, 42, .5); }.recommend-roster-heading { align-items: center; }.recommend-roster-chips { display: grid; grid-template-columns: repeat(auto-fill, minmax(155px, 1fr)); gap: 8px; }.recommend-roster-chip { display: flex; min-width: 0; align-items: center; gap: 9px; padding: 8px 9px; border: 1px solid rgba(148, 163, 184, .13); border-radius: 10px; background: rgba(15, 23, 42, .7); }.recommend-roster-chip img, .recommend-roster-avatar { flex: 0 0 31px; width: 31px; height: 31px; border-radius: 9px; object-fit: cover; }.recommend-roster-avatar { display: grid; place-items: center; background: rgba(59, 130, 246, .16); color: var(--recommend-blue-light); font-weight: 800; }.recommend-roster-info { display: grid; min-width: 0; gap: 2px; }.recommend-roster-info strong { overflow: hidden; color: #e2e8f0; font-size: 12px; text-overflow: ellipsis; white-space: nowrap; }.recommend-roster-info small { color: var(--recommend-text-muted); font-size: 10px; }.element-dot { flex: 0 0 7px; width: 7px; height: 7px; margin-left: auto; border-radius: 50%; background: #94a3b8; box-shadow: 0 0 0 3px rgba(148, 163, 184, .1); }.recommend-roster-empty, .recommend-roster-loading { display: flex; min-height: 100px; align-items: center; justify-content: center; gap: 8px; color: var(--recommend-text-muted); font-size: 12px; text-align: center; }

/* 生成中状态用蓝色呼吸轨道表达流式任务进度。 */
.recommend-generating-state { display: grid; min-height: 560px; place-content: center; justify-items: center; gap: 12px; text-align: center; }.recommend-generating-state h3 { margin: 0; color: var(--recommend-text); font-size: 22px; }.recommend-generating-state p { max-width: 420px; margin: 0; color: var(--recommend-text-secondary); font-size: 13px; }.recommend-large-progress { width: min(360px, 80vw); margin-top: 12px; }.recommend-orbit { position: relative; width: 78px; height: 78px; margin-bottom: 8px; border: 1px solid rgba(96, 165, 250, .25); border-radius: 50%; animation: recommend-orbit 4s linear infinite; }.recommend-orbit::after { position: absolute; inset: 12px; border: 1px solid rgba(59, 130, 246, .3); border-radius: 50%; content: ""; }.recommend-orbit span { position: absolute; width: 8px; height: 8px; border-radius: 50%; background: var(--recommend-blue-light); box-shadow: 0 0 14px var(--recommend-blue); }.recommend-orbit span:nth-child(1) { top: -4px; left: 35px; }.recommend-orbit span:nth-child(2) { right: 3px; bottom: 17px; }.recommend-orbit span:nth-child(3) { bottom: 5px; left: 15px; }

/* 推荐结果卡片强化队伍成员、循环顺序和装备动作标签。 */
.recommend-results { display: grid; gap: 14px; }.recommend-results-heading { align-items: center; padding-bottom: 2px; }.recommend-results-heading > span { color: var(--recommend-text-muted); font-size: 11px; }.recommend-team-card { display: grid; gap: 16px; padding: 18px; background: linear-gradient(145deg, rgba(18, 29, 47, .94), rgba(13, 21, 35, .9)); }.recommend-team-index, .recommend-team-head h4 { color: var(--recommend-blue-light); }.recommend-team-head h4 { color: var(--recommend-text); font-size: 18px; }.recommend-team-head .ant-btn { flex: 0 0 auto; }.recommend-members { display: grid; grid-template-columns: repeat(4, minmax(0, 1fr)); gap: 9px; }.recommend-member-card { display: flex; min-width: 0; gap: 10px; padding: 11px; border: 1px solid var(--recommend-border); border-radius: 11px; background: rgba(15, 23, 42, .68); }.recommend-member-avatar { flex: 0 0 38px; width: 38px; height: 38px; overflow: hidden; border-radius: 10px; background: rgba(59, 130, 246, .15); }.recommend-member-avatar img { width: 100%; height: 100%; object-fit: cover; }.recommend-member-avatar span { display: grid; width: 100%; height: 100%; place-items: center; color: var(--recommend-blue-light); font-weight: 800; }.recommend-member-main { min-width: 0; }.recommend-member-title { display: flex; align-items: center; justify-content: space-between; gap: 5px; }.recommend-member-title strong { overflow: hidden; color: var(--recommend-text); text-overflow: ellipsis; white-space: nowrap; }.element-badge { flex: 0 0 auto; padding: 2px 5px; border: 1px solid rgba(148, 163, 184, .2); border-radius: 4px; color: #cbd5e1; font-size: 9px; }.recommend-member-meta, .recommend-member-weapon, .recommend-member-card p, .recommend-equipment-block p, .recommend-equipment-block small { color: var(--recommend-text-secondary); font-size: 10px; line-height: 1.6; }.recommend-member-weapon { overflow: hidden; margin-top: 5px; text-overflow: ellipsis; white-space: nowrap; }.recommend-member-card p { margin: 5px 0 0; color: var(--recommend-text-muted); }.recommend-rotation { padding: 13px; border: 1px solid rgba(96, 165, 250, .14); border-radius: 10px; background: rgba(37, 99, 235, .08); }.recommend-subheading { display: flex; align-items: center; gap: 7px; color: #cbd5e1; font-size: 12px; }.recommend-subheading > span:last-child { margin-left: auto; color: var(--recommend-text-muted); font-size: 10px; }.recommend-step-icon { color: var(--recommend-blue-light); font-size: 17px; }.recommend-rotation ol { display: grid; gap: 7px; margin: 10px 0 0; padding: 0; list-style: none; color: var(--recommend-text-secondary); font-size: 12px; }.recommend-rotation li { display: flex; align-items: flex-start; gap: 8px; }.recommend-rotation li > span { display: grid; flex: 0 0 19px; width: 19px; height: 19px; place-items: center; border-radius: 50%; background: rgba(59, 130, 246, .2); color: var(--recommend-blue-light); font-size: 10px; }.recommend-equipment-collapse { margin-top: -3px; border-top: 1px solid var(--recommend-border); }.recommend-equipment-member { display: grid; gap: 9px; padding: 9px 0 13px; border-bottom: 1px solid var(--recommend-border); }.recommend-equipment-member:last-child { border-bottom: 0; }.recommend-equipment-member h5 { margin: 0; color: var(--recommend-text); font-size: 13px; }.recommend-equipment-block { display: grid; gap: 4px; padding: 11px 12px; border: 1px solid var(--recommend-border); border-radius: 9px; background: rgba(15, 23, 42, .65); }.recommend-equipment-block p { margin: 0; }.recommend-equipment-block small { color: var(--recommend-text-muted); }.recommend-action-badge, .recommend-owner-badge { display: inline-flex; align-items: center; padding: 3px 7px; border-radius: 999px; font-size: 10px; font-weight: 700; }.recommend-action-badge.is-keep { background: rgba(34, 197, 94, .13); color: #86efac; }.recommend-action-badge.is-change { background: rgba(251, 146, 60, .13); color: #fdba74; }.recommend-equipment-owner { display: flex; align-items: center; gap: 7px; color: var(--recommend-text-secondary); font-size: 10px; }.recommend-owner-badge { background: rgba(96, 165, 250, .12); color: var(--recommend-blue-light); }.recommend-artifact-list { display: grid; gap: 4px; margin-top: 7px; overflow-x: auto; }.recommend-artifact-head, .recommend-artifact-row { display: grid; grid-template-columns: minmax(180px, 1.5fr) minmax(90px, .7fr) 55px minmax(90px, .7fr); gap: 8px; min-width: 560px; align-items: center; padding: 6px 8px; font-size: 10px; }.recommend-artifact-head { color: var(--recommend-blue-light); font-weight: 700; }.recommend-artifact-row { border-radius: 6px; background: rgba(30, 41, 59, .58); color: var(--recommend-text-secondary); }

/* Ant Design 控件统一使用深色字段、蓝色选中态和柔和占位色。 */
.ai-team-recommend :deep(.ant-select-selector), .ai-team-recommend :deep(.ant-input), .ai-team-recommend :deep(.ant-input-affix-wrapper), .ai-team-recommend :deep(.ant-textarea), .ai-team-recommend :deep(textarea) { border-color: rgba(148, 163, 184, .22) !important; background: rgba(15, 23, 42, .72) !important; color: #e2e8f0 !important; box-shadow: none !important; }.ai-team-recommend :deep(.ant-select-selection-item), .ai-team-recommend :deep(.ant-select-selection-placeholder), .ai-team-recommend :deep(.ant-input), .ai-team-recommend :deep(textarea) { color: #e2e8f0 !important; }.ai-team-recommend :deep(.ant-select-selection-placeholder), .ai-team-recommend :deep(input::placeholder), .ai-team-recommend :deep(textarea::placeholder) { color: #64748b !important; }.ai-team-recommend :deep(.ant-select-focused .ant-select-selector), .ai-team-recommend :deep(.ant-input:focus), .ai-team-recommend :deep(.ant-input-focused), .ai-team-recommend :deep(textarea:focus) { border-color: rgba(96, 165, 250, .8) !important; box-shadow: 0 0 0 2px rgba(59, 130, 246, .13) !important; }.ai-team-recommend :deep(.ant-radio-button-wrapper) { border-color: rgba(148, 163, 184, .22) !important; background: rgba(15, 23, 42, .72) !important; color: #94a3b8 !important; }.ai-team-recommend :deep(.ant-radio-button-wrapper::before) { background: rgba(148, 163, 184, .22) !important; }.ai-team-recommend :deep(.ant-radio-button-wrapper-checked) { border-color: var(--recommend-blue) !important; background: linear-gradient(135deg, #2563eb, #1d4ed8) !important; color: #eff6ff !important; }.ai-team-recommend :deep(.ant-switch) { background: rgba(71, 85, 105, .7); }.ai-team-recommend :deep(.ant-switch-checked) { background: var(--recommend-blue); }.ai-team-recommend :deep(.ant-collapse) { color: var(--recommend-text-secondary); }.ai-team-recommend :deep(.ant-collapse-header), .ai-team-recommend :deep(.ant-collapse-content), .ai-team-recommend :deep(.ant-collapse-content-box) { border-color: var(--recommend-border) !important; background: transparent !important; color: var(--recommend-text-secondary) !important; }.ai-team-recommend :deep(.ant-collapse-header) { padding: 13px 0 !important; color: var(--recommend-text) !important; font-weight: 700; }.ai-team-recommend :deep(.ant-alert) { border-color: rgba(148, 163, 184, .18); background: rgba(15, 23, 42, .72); }.ai-team-recommend :deep(.ant-alert-message), .ai-team-recommend :deep(.ant-alert-description) { color: #cbd5e1; }.ai-team-recommend :deep(.ant-alert-description) { color: #94a3b8; }.ai-team-recommend :deep(.ant-btn-default), .ai-team-recommend :deep(.recommend-refresh-button) { border-color: rgba(148, 163, 184, .22); background: rgba(15, 23, 42, .72); color: #cbd5e1; }.ai-team-recommend :deep(.ant-btn-default:hover), .ai-team-recommend :deep(.recommend-refresh-button:hover) { border-color: rgba(96, 165, 250, .6); color: #bfdbfe; }

/* 下拉弹层挂载到 body，使用全局类补足深色浮层样式。 */
:global(.recommend-dark-popup) { border: 1px solid rgba(148, 163, 184, .22) !important; background: #111c2c !important; }.recommend-dark-popup :global(.ant-select-item) { color: #cbd5e1 !important; }.recommend-dark-popup :global(.ant-select-item-option-active) { background: rgba(59, 130, 246, .16) !important; }.recommend-dark-popup :global(.ant-select-item-option-selected) { background: rgba(37, 99, 235, .3) !important; color: #eff6ff !important; }

/* 元素点和徽章使用低饱和颜色，避免抢过角色名称。 */
.element-pyro { background: #fb923c; color: #fed7aa; }.element-hydro { background: #60a5fa; color: #bfdbfe; }.element-anemo { background: #67e8f9; color: #cffafe; }.element-electro { background: #c084fc; color: #e9d5ff; }.element-dendro { background: #86efac; color: #dcfce7; }.element-cryo { background: #a5f3fc; color: #cffafe; }.element-geo { background: #facc15; color: #fef08a; }.element-unknown { background: #94a3b8; color: #e2e8f0; }

/* 响应式规则让窄屏回到单栏，并保持结果卡片可读。 */
@keyframes recommend-progress { 0% { transform: translateX(-120%); } 50% { transform: translateX(90%); } 100% { transform: translateX(250%); } }
@keyframes recommend-orbit { to { transform: rotate(360deg); } }
@media (max-width: 1080px) { .recommend-workbench { grid-template-columns: 1fr; }.recommend-config-panel { grid-template-columns: repeat(2, minmax(0, 1fr)); align-items: start; }.recommend-panel-heading, .recommend-source-switcher, .recommend-source-fields, .recommend-form-stack, .recommend-action-block, .recommend-inline-alert { grid-column: 1 / -1; }.recommend-content-panel { min-height: 0; }.recommend-members { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 680px) { .ai-team-recommend { padding: 13px; }.recommend-topbar, .recommend-team-head { display: grid; }.recommend-topbar-meta { justify-items: start; }.recommend-config-panel { display: grid; grid-template-columns: 1fr; padding: 14px; }.recommend-panel-heading, .recommend-source-switcher, .recommend-source-fields, .recommend-form-stack, .recommend-action-block, .recommend-inline-alert { grid-column: auto; }.recommend-source-switcher { grid-template-columns: 1fr auto; }.recommend-source-switcher .recommend-field-label { grid-column: 1 / -1; }.recommend-field-grid, .recommend-members { grid-template-columns: 1fr; }.recommend-empty-intro { align-items: flex-start; padding: 18px; }.recommend-empty-icon { flex-basis: 44px; width: 44px; height: 44px; font-size: 21px; }.recommend-content-panel { padding: 14px; }.recommend-results-heading, .recommend-roster-heading { align-items: flex-start; } }
</style>
