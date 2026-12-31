<template>
  <section class="txt-workspace" :class="{ 'txt-workspace--embedded': props.embedded }" aria-label="TXT 战斗策略工作区">
    <!-- 标题和操作始终显示文件身份，区分未保存草稿、原策略和当前会话副本。 -->
    <header v-if="!props.embedded" class="txt-topbar">
      <div><span class="txt-eyebrow">TXT 战斗策略</span><h2>{{ vm.path || '新策略' }}<span v-if="vm.dirty" class="txt-dirty">未保存</span></h2><p>中文编排与文本同步，连招随选随插。</p></div>
      <div class="txt-toolbar">
        <a-button :disabled="vm.busy" @click="vm.newDocument">新建</a-button>
        <a-button :disabled="vm.busy" @click="fileInput?.click()">导入 TXT</a-button>
        <a-button @click="vm.download">下载</a-button>
         <a-button @click="vm.copy()">复制</a-button>
         <a-button :disabled="!vm.content" @click="convertToJson">转为 JSON 策略</a-button>
        <a-button @click="code?.undo()">撤销</a-button><a-button @click="code?.redo()">重做</a-button>
        <a-button type="primary" :loading="vm.busy" :disabled="!vm.catalogReady" @click="vm.prepareSave()">{{ vm.path && !vm.owned ? '另存为副本' : '保存策略' }}</a-button>
        <a-dropdown v-if="vm.path"><a-button :disabled="vm.busy">更多保存 ▾</a-button><template #overlay><a-menu><a-menu-item @click="vm.prepareSave(true)">另存为副本</a-menu-item><a-menu-item @click="vm.prepareSave(false, true)">覆盖原文件（自动备份）</a-menu-item></a-menu></template></a-dropdown>
      </div>
    </header>
    <input ref="fileInput" type="file" accept=".txt,text/plain" hidden @change="handleImport" />

    <!-- 恢复草稿由用户主动选择，加载列表或切换账户不会替换正文。 -->
    <a-alert v-if="vm.recoverableDraft" type="info" show-icon message="发现上次未保存的草稿" class="txt-notice"><template #description><a-button size="small" @click="recoverDraft">恢复草稿</a-button><a-button type="link" size="small" @click="vm.discardDraft">丢弃旧草稿</a-button></template></a-alert>
    <a-alert v-if="vm.catalogError" type="error" :message="vm.catalogError" show-icon class="txt-notice"><template #description><a-button size="small" @click="vm.loadCatalog">重试加载动作目录</a-button></template></a-alert>
    <a-alert v-if="vm.saveError" type="error" :message="vm.saveError" show-icon class="txt-notice"><template #description><span>编辑内容已保留。</span><template v-if="!props.embedded"><a-button v-if="vm.path" type="link" @click="vm.openFile(vm.path)">重新读取</a-button><a-button type="link" @click="vm.prepareSave(true)">另存为</a-button></template></template></a-alert>

    <div class="txt-layout" :class="{ 'txt-layout--single': editorView !== 'split' }">
      <!-- 文件栏从 BetterGI 实际目录读取，完整相对路径用于区分子目录同名策略。 -->
        <aside v-if="!props.embedded" class="txt-files txt-panel" :class="{ 'txt-files--collapsed': filesCollapsed }">
         <div class="txt-panel-title"><strong v-if="!filesCollapsed">策略文件</strong><a-button type="text" size="small" :aria-expanded="!filesCollapsed" aria-controls="txt-file-list" @click="filesCollapsed = !filesCollapsed">{{ filesCollapsed ? '展开' : '折叠' }}</a-button><a-button v-if="!filesCollapsed" type="text" size="small" aria-label="刷新策略文件" @click="vm.loadFiles">刷新</a-button></div>
         <template v-if="!filesCollapsed">
           <a-input v-model:value="vm.fileSearch" placeholder="搜索文件或目录" allow-clear aria-label="搜索策略文件" />
           <a-alert v-if="vm.listError" type="warning" :message="vm.listError" class="txt-notice" />
           <a-spin :spinning="vm.loading"><div id="txt-file-list" class="txt-file-list"><button v-for="file in vm.visibleFiles" :key="file.path" class="txt-file" :class="{ selected: vm.path === file.path }" :disabled="vm.busy" @click="vm.openFile(file.path)"><span>TXT</span><strong>{{ file.path }}</strong><small>{{ (file.size / 1024).toFixed(1) }} KB</small></button><a-empty v-if="!vm.visibleFiles.length" :image="simpleImage" description="暂无策略，可新建或导入" /></div></a-spin>
           <p class="txt-hint">读取 BetterGI 的 AutoFight 目录及子目录。打开已有文件后默认另存副本。</p>
         </template>
       </aside>

       <!-- 桌面默认分屏，小屏幕自动切换为单栏；编辑器实例始终保留。 -->
        <div class="txt-view-switch"><span>编辑视图</span><a-radio-group v-model:value="editorView" button-style="solid" aria-label="编辑视图"><a-radio-button value="split">分屏对比</a-radio-button><a-radio-button value="visual">仅中文编排</a-radio-button><a-radio-button value="text">仅 TXT 文本</a-radio-button></a-radio-group><a-button v-if="props.embedded" size="small" @click="openAuxDrawer('library')">连招库</a-button></div>
       <main v-show="editorView !== 'text'" class="txt-visual txt-panel">
        <div class="txt-panel-title"><strong>出场与动作</strong><span>{{ vm.parsed.segments.length }} 段</span></div>
        <div class="txt-new-character"><a-select v-model:value="vm.newCharacter" :options="vm.characterOptions" show-search placeholder="选择角色" aria-label="新增出场角色" /><a-button :disabled="!vm.catalogReady" @click="vm.appendSegment()">＋ 出场段</a-button></div>
        <div class="txt-segments" aria-label="角色出场顺序"><button v-for="(item, index) in vm.parsed.segments" :key="item.from" :class="{ active: index === vm.activeIndex, invalid: !item.valid }" @click="vm.selectSegment(index)"><small>{{ index + 1 }}</small>{{ item.character }}<em>{{ item.rounds ? `轮 ${item.rounds}` : '每轮' }}</em></button></div>
        <a-empty v-if="!vm.segment" :image="simpleImage" description="选择角色添加出场段，或直接输入 TXT" />
        <template v-else>
          <div class="txt-round-control"><label>轮次</label><a-select :value="vm.segment.rounds ? 'selected' : 'all'" style="width: 105px" @change="changeRoundMode"><a-select-option value="all">每轮</a-select-option><a-select-option value="selected">指定轮次</a-select-option></a-select><a-input v-model:value="vm.roundInput" placeholder="如 1,3-5；空为每轮" aria-label="指定执行轮次" @press-enter="vm.updateRounds" /><a-button :disabled="!vm.segment.valid" @click="vm.updateRounds">应用</a-button></div>
           <a-alert v-if="!vm.segment.valid" type="warning" message="此段存在错误，可在动作参数或 TXT 中修正；修正后可继续排序。" />
           <div v-if="vm.checkedActions.length" class="txt-batch-toolbar" role="toolbar" aria-label="已选动作批量操作"><strong>已选 {{ vm.checkedActions.length }} 个动作</strong><a-button size="small" @click="vm.batchDuplicate">批量复制</a-button><a-button size="small" danger @click="vm.batchDelete">批量删除</a-button><a-button size="small" @click="vm.batchAdjustDuration(-0.1)">批量时长 -0.1s</a-button><a-button size="small" @click="vm.batchAdjustDuration(0.1)">批量时长 +0.1s</a-button></div>
           <div class="txt-actions" aria-label="当前段动作列表">
            <!-- 行标识不跟随正文长度变化，避免输入参数时控件被重建、焦点跳走。 -->
             <article v-for="(action, index) in vm.segment.actions" :key="`${vm.activeIndex}-${index}`" class="txt-action" :class="{ active: vm.selectedAction === index }" :draggable="vm.segment.valid" role="button" tabindex="0" :aria-label="`动作 ${index + 1}`" @dragstart="startDrag(index, $event)" @dragover.prevent @drop.prevent="dropAction(index)" @click="vm.selectAction(index)" @keydown.enter="vm.selectAction(index)" @keydown.space.prevent="vm.selectAction(index)">
              <a-checkbox :checked="vm.checkedActions.includes(index)" :disabled="!vm.segment.valid" :aria-label="`选择动作 ${index + 1}`" @click.stop @change="toggleChecked(index, $event.target.checked)" />
              <span class="txt-action-number">{{ index + 1 }}</span>
              <TxtActionFields v-if="action.definition" :action="action" :catalog="vm.catalog" :label="`动作 ${index + 1} `" @select="vm.selectAction(index)" @change="value => vm.updateAction(index, value)" />
              <div v-else class="txt-action-label"><strong>待修正动作</strong><code>{{ action.text }}</code></div>
              <div class="txt-action-tools"><a-button size="small" type="text" :disabled="!vm.segment.valid || index === 0" aria-label="动作上移" @click.stop="vm.move(index, index - 1)">↑</a-button><a-button size="small" type="text" :disabled="!vm.segment.valid || index === vm.segment.actions.length - 1" aria-label="动作下移" @click.stop="vm.move(index, index + 1)">↓</a-button><a-button size="small" type="text" :disabled="!vm.segment.valid" @click.stop="vm.duplicate(index)">复制</a-button><a-button size="small" type="text" danger :disabled="!vm.segment.valid" @click.stop="vm.remove(index)">删除</a-button></div>
            </article>
          </div>
          <div class="txt-row"><a-button :disabled="!vm.segment.valid" @click="vm.favoriteSelection">收藏选中动作{{ vm.checkedActions.length ? ` (${vm.checkedActions.length})` : '（整段）' }}</a-button><small class="txt-hint">可拖动排序；手机使用 ↑ ↓</small></div>
        </template>
        <!-- 添加和修改都在列表内完成，不经过动作弹窗。 -->
        <div class="txt-action-library"><h4>添加动作 <small>点击添加，参数在列表内直接修改</small></h4><div class="txt-action-buttons"><a-tooltip v-for="action in vm.catalog.actions" :key="action.method" :title="action.description"><button @click="vm.addAction(action)">{{ action.label }}<code>{{ action.method }}</code></button></a-tooltip></div></div>
      </main>

       <section v-show="editorView !== 'visual'" class="txt-text txt-panel">
        <div class="txt-panel-title"><strong>TXT 文本</strong><span>Ctrl+S 保存 · Ctrl+F 查找</span></div>
        <TxtCodeEditor v-if="vm.catalogReady" ref="code" v-model="vm.content" :catalog="vm.catalog" :diagnostics="vm.diagnostics" @selection="vm.onSelection" @save="save" @focus="vm.insertionMode = 'text'" />
        <a-skeleton v-else active />
        <div class="txt-text-status"><span :class="vm.errors.length ? 'error' : 'success'">{{ vm.errors.length ? `${vm.errors.length} 个错误` : '语法检查通过' }}</span><span>{{ vm.warnings.length }} 条建议</span><span>{{ vm.content.split('\n').length }} 行</span></div>
        <p class="txt-hint">{{ vm.insertionMode === 'text' ? '新动作插入文本光标位置' : '新动作插入当前选中动作之后，未选动作则追加到段末' }}。空行和注释按原文保留。</p>
      </section>

      <!-- 素材库将通用、角色和主机收藏分开，来源和适用条件在插入前展示。 -->
        <div v-if="!props.embedded" class="txt-bottom-tabs txt-panel">
       <a-tabs v-model:active-key="bottomTab" aria-label="策略辅助区">
       <a-tab-pane key="library" tab="连招库">
       <section class="txt-library">
        <div class="txt-panel-title"><strong>连招库</strong><a-input v-model:value="vm.librarySearch" placeholder="搜索名称、角色或说明" allow-clear style="max-width: 280px" aria-label="搜索连招" /></div>
        <a-tabs v-model:active-key="vm.libraryTab"><a-tab-pane key="generic" tab="通用片段" /><a-tab-pane key="character" tab="角色连招" /><a-tab-pane key="personal" tab="我的连招 · 主机共享" /></a-tabs>
        <p v-if="vm.libraryTab === 'character' && !vm.librarySearch" class="txt-hint">显示 {{ vm.segment?.character || vm.newCharacter || '所有角色' }} 的连招；搜索可查看其他角色。</p>
        <div v-if="vm.libraryTab === 'personal'" class="txt-row"><span class="txt-hint">电脑和手机共用这台 ABGI 的收藏。</span><a-button size="small" @click="vm.refreshSnippets">刷新收藏</a-button></div>
        <a-alert v-if="vm.snippetError" type="error" :message="vm.snippetError" />
        <div class="txt-snippets"><article v-for="item in vm.libraryItems" :key="item.id" class="txt-snippet"><div><strong>{{ item.name }}</strong><span v-if="item.character" class="txt-chip">{{ item.character }}</span></div><p>{{ item.description }}</p><code>{{ item.content }}</code><div class="txt-row"><a-button type="primary" size="small" @click="vm.openSnippet(item)">预览并插入</a-button><template v-if="item.category === 'personal'"><a-button size="small" @click="vm.editFavorite(item)">编辑</a-button><a-button size="small" danger @click="vm.deleteFavorite(item)">删除</a-button></template><small v-else>{{ /^https:/u.test(item.source) ? '来源：BetterGI 官方示例' : item.source }}</small></div></article><a-empty v-if="!vm.libraryItems.length" :image="simpleImage" description="暂无匹配连招" /></div>
       </section>
        </a-tab-pane>
        <a-tab-pane key="preview" tab="执行顺序预览">
       <!-- 预览只列出指定轮次的顺序，不模拟技能是否成功或伤害结果。 -->
       <section class="txt-bottom"><div class="txt-panel-title"><strong>执行顺序预览</strong><label>第 <a-input-number v-model:value="vm.previewRound" :min="1" :max="2147483647" :precision="0" size="small" aria-label="预览轮次" /> 轮</label></div><div class="txt-preview"><div v-for="(item, index) in vm.preview" :key="item.from"><span>{{ index + 1 }}</span><strong>{{ item.character }}</strong><code>{{ item.actions.map(action => action.text).join(' → ') }}</code></div><p v-if="!vm.preview.length" class="txt-hint">本轮没有匹配动作。</p></div><p class="txt-hint">展示语句顺序和轮次筛选；实际技能释放、冷却及结束检测以游戏与 BetterGI 为准。</p></section>
       </a-tab-pane>
       <a-tab-pane key="diagnostics"><template #tab>检查结果 <a-badge v-if="vm.errors.length" :count="vm.errors.length" :overflow-count="99" /></template>
        <section class="txt-diagnostics"><div class="txt-panel-title"><strong>检查结果</strong><a :href="vm.catalog.docUrl || 'https://www.bettergi.com/feats/task/domain.html'" target="_blank" rel="noreferrer">官方语法文档 ↗</a></div><a-alert v-if="vm.remoteError" type="warning" :message="`服务端校验暂不可用：${vm.remoteError}；保存时会再次校验`" /><ul><li v-for="(item, index) in vm.diagnostics" :key="`${item.from}-${index}`" :class="item.severity"><button @click="vm.jumpTo(item)"><strong>{{ item.severity === 'error' ? '错误' : '建议' }} · {{ item.line }}:{{ item.column }}</strong><span>{{ item.message }}</span></button><a-button v-if="item.message.includes('行尾注释')" size="small" @click="vm.fixComment(item)">移到上一行</a-button><a-button v-if="item.fixType" size="small" type="primary" @click="vm.fixDiagnostic(item)">{{ item.fixLabel }}</a-button></li></ul><p v-if="!vm.diagnostics.length" class="txt-hint">当前没有发现语法问题。</p></section>
       </a-tab-pane>
       </a-tabs>
        </div>

        <!-- 抽屉内复用 TXT 的原有辅助逻辑，不改变插入、预览和诊断行为。 -->
        <a-drawer v-if="props.embedded" v-model:open="auxDrawerOpen" :title="auxDrawerTitle" placement="right" width="min(760px, 94vw)" root-class-name="txt-aux-drawer">
          <div class="txt-bottom-tabs txt-panel txt-bottom-tabs--drawer">
            <a-tabs v-model:active-key="bottomTab" aria-label="策略辅助区">
              <a-tab-pane key="library" tab="连招库">
                <section class="txt-library">
                  <div class="txt-panel-title"><strong>连招库</strong><a-input v-model:value="vm.librarySearch" placeholder="搜索名称、角色或说明" allow-clear style="max-width: 280px" aria-label="搜索连招" /></div>
                  <a-tabs v-model:active-key="vm.libraryTab"><a-tab-pane key="generic" tab="通用片段" /><a-tab-pane key="character" tab="角色连招" /><a-tab-pane key="personal" tab="我的连招 · 主机共享" /></a-tabs>
                  <p v-if="vm.libraryTab === 'character' && !vm.librarySearch" class="txt-hint">显示 {{ vm.segment?.character || vm.newCharacter || '所有角色' }} 的连招；搜索可查看其他角色。</p>
                  <div v-if="vm.libraryTab === 'personal'" class="txt-row"><span class="txt-hint">电脑和手机共用这台 ABGI 的收藏。</span><a-button size="small" @click="vm.refreshSnippets">刷新收藏</a-button></div>
                  <a-alert v-if="vm.snippetError" type="error" :message="vm.snippetError" />
                  <div class="txt-snippets"><article v-for="item in vm.libraryItems" :key="item.id" class="txt-snippet"><div><strong>{{ item.name }}</strong><span v-if="item.character" class="txt-chip">{{ item.character }}</span></div><p>{{ item.description }}</p><code>{{ item.content }}</code><div class="txt-row"><a-button type="primary" size="small" @click="vm.openSnippet(item)">预览并插入</a-button><template v-if="item.category === 'personal'"><a-button size="small" @click="vm.editFavorite(item)">编辑</a-button><a-button size="small" danger @click="vm.deleteFavorite(item)">删除</a-button></template><small v-else>{{ /^https:/u.test(item.source) ? '来源：BetterGI 官方示例' : item.source }}</small></div></article><a-empty v-if="!vm.libraryItems.length" :image="simpleImage" description="暂无匹配连招" /></div>
                </section>
              </a-tab-pane>
              <a-tab-pane key="preview" tab="执行顺序预览">
                <section class="txt-bottom"><div class="txt-panel-title"><strong>执行顺序预览</strong><label>第 <a-input-number v-model:value="vm.previewRound" :min="1" :max="2147483647" :precision="0" size="small" aria-label="预览轮次" /> 轮</label></div><div class="txt-preview"><div v-for="(item, index) in vm.preview" :key="item.from"><span>{{ index + 1 }}</span><strong>{{ item.character }}</strong><code>{{ item.actions.map(action => action.text).join(' → ') }}</code></div><p v-if="!vm.preview.length" class="txt-hint">本轮没有匹配动作。</p></div><p class="txt-hint">展示语句顺序和轮次筛选；实际技能释放、冷却及结束检测以游戏与 BetterGI 为准。</p></section>
              </a-tab-pane>
              <a-tab-pane key="diagnostics"><template #tab>检查结果 <a-badge v-if="vm.errors.length" :count="vm.errors.length" :overflow-count="99" /></template>
                <section class="txt-diagnostics"><div class="txt-panel-title"><strong>检查结果</strong><a :href="vm.catalog.docUrl || 'https://www.bettergi.com/feats/task/domain.html'" target="_blank" rel="noreferrer">官方语法文档 ↗</a></div><a-alert v-if="vm.remoteError" type="warning" :message="`服务端校验暂不可用：${vm.remoteError}；保存时会再次校验`" /><ul><li v-for="(item, index) in vm.diagnostics" :key="`${item.from}-${index}`" :class="item.severity"><button @click="vm.jumpTo(item)"><strong>{{ item.severity === 'error' ? '错误' : '建议' }} · {{ item.line }}:{{ item.column }}</strong><span>{{ item.message }}</span></button><a-button v-if="item.message.includes('行尾注释')" size="small" @click="vm.fixComment(item)">移到上一行</a-button><a-button v-if="item.fixType" size="small" type="primary" @click="vm.fixDiagnostic(item)">{{ item.fixLabel }}</a-button></li></ul><p v-if="!vm.diagnostics.length" class="txt-hint">当前没有发现语法问题。</p></section>
              </a-tab-pane>
            </a-tabs>
          </div>
        </a-drawer>
     </div>

    <!-- 文件名与目标目录分开输入，更新模式不允许偷偷切换覆盖目标。 -->
    <a-modal v-model:open="vm.saveOpen" :title="vm.saveMode === 'update' ? '覆盖原策略' : '保存新的 TXT 策略'" ok-text="保存" cancel-text="取消" :confirm-loading="vm.busy" :ok-button-props="{ disabled: vm.errors.length > 0 }" @ok="submitSave" @cancel="vm.cancelPendingSave">
      <a-form layout="vertical"><a-form-item label="保存目录"><a-select v-model:value="vm.saveDirectory" :disabled="vm.saveMode === 'update'" :options="vm.directories.map(value => ({ value, label: value || 'AutoFight 根目录' }))" /></a-form-item><a-form-item label="文件名"><a-input v-model:value="vm.saveName" :disabled="vm.saveMode === 'update'" placeholder="例如：我的钟那芙琴.txt" @press-enter="submitSave" /></a-form-item></a-form><a-alert v-if="vm.saveError" type="error" :message="vm.saveError" /><p class="txt-hint">{{ vm.saveMode === 'create' ? '新建不会覆盖同名文件，保存后请在 BetterGI 选择新策略。' : '覆盖前会备份原文件，检测到外部修改时将停止保存。' }}</p>
    </a-modal>

    <!-- 连招调整仅修改插入副本，不直接改变内置模板或主机收藏。 -->
    <a-modal v-model:open="vm.snippetOpen" title="预览并插入连招" width="720px" ok-text="插入连招" cancel-text="取消" :ok-button-props="{ disabled: vm.snippetDiagnostics.length > 0 }" @ok="vm.submitSnippet">
      <h3>{{ vm.snippetDraft.name }}</h3><p>{{ vm.snippetDraft.description }}</p><p v-if="vm.snippetDraft.character">适用角色：{{ vm.snippetDraft.character }}</p><a v-if="/^https:\/\//u.test(vm.snippetDraft.source || '')" :href="vm.snippetDraft.source" target="_blank" rel="noreferrer">查看来源文档 ↗</a><span v-else class="txt-hint">{{ vm.snippetDraft.source }}</span>
      <a-form layout="vertical"><a-form-item label="插入位置"><a-select v-model:value="vm.snippetTarget"><a-select-option value="segment">当前出场段{{ vm.segment ? ` · ${vm.segment.character}` : '（自动新建）' }}</a-select-option><a-select-option value="text">文本光标处</a-select-option><a-select-option value="new">新增 {{ vm.snippetDraft.character || vm.newCharacter }} 出场段</a-select-option></a-select></a-form-item><a-form-item label="动作内容"><a-textarea v-model:value="vm.snippetDraft.content" :rows="4" /></a-form-item><div class="txt-timings"><label v-for="(timing, index) in vm.snippetTimings" :key="index">{{ index + 1 }}. {{ timing.method }} 秒<a-input-number :value="timing.value" :min="0" :step="0.1" size="small" @change="value => vm.setTiming(timing, value)" /></label></div><a-form-item label="重复次数（展开整个片段，包含 E/Q 起手）"><a-input-number v-model:value="vm.snippetRepeat" :min="1" :max="50" :precision="0" /></a-form-item></a-form><pre class="txt-code-preview">{{ vm.snippetText }}</pre><a-alert v-if="vm.snippetDiagnostics.length" type="error" :message="vm.snippetDiagnostics[0].message" />
    </a-modal>

    <a-modal v-model:open="vm.favoriteOpen" :title="vm.favoriteDraft.id ? '编辑主机收藏' : '收藏连续动作'" ok-text="保存到主机" cancel-text="取消" :confirm-loading="vm.favoriteBusy" @ok="vm.saveFavorite">
      <!-- 收藏保存动作串及用途，角色只是适用标签，不嵌入正文。 -->
      <a-form layout="vertical"><a-form-item label="连招名称" required><a-input v-model:value="vm.favoriteDraft.name" :maxlength="80" /></a-form-item><a-form-item label="适用角色（可留空作为通用片段）"><a-select v-model:value="vm.favoriteDraft.character" :options="vm.characterOptions" show-search allow-clear /></a-form-item><a-form-item label="用途与前提"><a-textarea v-model:value="vm.favoriteDraft.description" :maxlength="1000" :rows="2" /></a-form-item><a-form-item label="动作串"><a-textarea v-model:value="vm.favoriteDraft.content" :rows="4" /></a-form-item></a-form><p class="txt-hint">保存到这台 ABGI，其他浏览器刷新收藏后可用。</p>
    </a-modal>
  </section>
</template>

<script setup>
// 编排界面只承载交互，解析、文件与收藏状态分别放在辅助模块中。
import { computed, defineAsyncComponent, nextTick, reactive, ref, watch } from 'vue'
import { Empty, message } from 'ant-design-vue'
import { EditorView } from '@codemirror/view'
import { undoDepth, redoDepth } from '@codemirror/commands'
import { useTxtStrategyEditor } from './useTxtStrategyEditor.mjs'
import { normalizeNewlines } from './txtStrategyModel.mjs'
import TxtActionFields from './TxtActionFields.vue'
const TxtCodeEditor = defineAsyncComponent(() => import('./TxtCodeEditor.vue'))
const props = defineProps({
  // 当前数据源角色只改变编排候选项，不改变 TXT 文件与解析逻辑。
  characterRecords: { type: Array, default: () => [] },
  dataSource: { type: String, default: 'mys' },
  moongazerUid: { type: [String, Number], default: '' },
  strategyContext: { type: Object, default: null },
  documentId: { type: Number, default: 0 },
  // 外层 CombatStrategyWorkbench 接管统一顶栏和策略文件树时启用嵌入契约。
  embedded: { type: Boolean, default: false },
})
const emit = defineEmits(['convert-to-json', 'state-change', 'saved'])
const characterRecords = ref(props.characterRecords)
const dataSource = ref(props.dataSource)
const editorView = ref('split')
watch(() => props.characterRecords, (value) => { characterRecords.value = value }, { deep: true })
watch(() => props.dataSource, (value) => { dataSource.value = value })
const logic = useTxtStrategyEditor({ characterRecords, dataSource, editorView })
const { code, fileInput } = logic
const vm = reactive(logic)
const simpleImage = Empty.PRESENTED_IMAGE_SIMPLE
const filesCollapsed = ref(false)
const bottomTab = ref('library')
const auxDrawerOpen = ref(false)
const auxDrawerTitle = computed(() => ({ library: '连招库', preview: '执行顺序预览', diagnostics: '检查结果' }[bottomTab.value] || '策略辅助区'))
let dragged = null

// 转换事件携带当前文件名和正文，父页面负责切换 JSON 编辑器并注入草稿。
function convertToJson() { if (vm.content.trim()) emit('convert-to-json', { fileName: fileName.value || '新战斗策略.txt', content: vm.content }); else message.info('请先编写或导入 TXT 策略。') }

// 拖动仅允许在同一个角色段内重排，跨段操作由文本编辑显式完成。
function startDrag(index, event) { dragged = { segment: vm.activeIndex, index }; event.dataTransfer.effectAllowed = 'move'; event.dataTransfer.setData('text/plain', String(index)) }
function dropAction(index) { if (dragged?.segment === vm.activeIndex) vm.move(dragged.index, index); dragged = null }
function toggleChecked(index, checked) { vm.checkedActions = checked ? [...vm.checkedActions, index] : vm.checkedActions.filter(item => item !== index) }
function changeRoundMode(value) { vm.roundInput = value === 'all' ? '' : vm.roundInput || '1'; vm.updateRounds() }

// 抽屉入口统一切换底部辅助页，外层工作台也可以通过 defineExpose 触发。
function openAuxDrawer(tab = 'library') {
  bottomTab.value = ['library', 'preview', 'diagnostics'].includes(tab) ? tab : 'library'
  auxDrawerOpen.value = true
}

// 使用现有草稿恢复事务初始化正文、保存基线和版本，并清空跨文档的编辑器历史。
const draftName = ref('')
const revision = ref(0)
const restoredDocument = ref(0)
const fileName = computed(() => vm.path || draftName.value)
const docId = computed(() => `txt-${props.documentId}-${restoredDocument.value}`)
async function loadExternalContent(path, content, version) {
  const text = normalizeNewlines(String(content ?? ''))
  await vm.loadExternalContent(String(path || ''), text, String(version || ''))
  draftName.value = ''
  restoredDocument.value++
  await nextTick()
  code.value?.reset(text)
  emitState()
}
async function recoverDraft() {
  // 用户取消恢复时保留当前文档标识与反馈历史。
  const original = vm.recoverableDraft
  await vm.recoverDraft()
  if (!original || vm.recoverableDraft === original) return
  restoredDocument.value++
  draftName.value = ''
  await nextTick()
  emitState()
}

// 导入复用 TXT 校验与 UTF-8 解码；工作台也可直接交接 File。
function importFile(file, decodedText) {
  if (!file) return fileInput.value?.click()
  // 工作台已经在旧文档卸载前完成 UTF-8 解码，直接交接正文，避免再次读取文件。
  if (props.embedded && typeof decodedText === 'string' && !vm.path && !vm.dirty) {
    draftName.value = vm.saveName = file.name
    vm.content = normalizeNewlines(decodedText)
    restoredDocument.value++
    return nextTick(() => code.value?.reset(vm.content))
  }
  return handleImport({ target: { files: [file], value: '' } })
}
async function handleImport(event) {
  const file = event.target.files?.[0]
  await vm.importFile(event)
  if (file && !vm.path && vm.saveName === file.name && !vm.loading) {
    draftName.value = file.name
    restoredDocument.value++
  }
  await nextTick()
  emitState()
}
function save() { return vm.prepareSave() }
function submitSave() { if (!vm.errors.length) return vm.submitSave(); vm.cancelPendingSave(); return false }
watch(() => vm.busy, (busy, wasBusy) => {
  if (wasBusy && !busy && vm.owned && !vm.saveError && vm.path) emit('saved', { fileName: vm.path, version: vm.version, documentId: docId.value })
})

// 用源码区间或角色、动作名称定位，不根据模型文本修改策略。
async function locateFinding(finding) {
  const name = String(finding?.actionName || '').trim().toLowerCase()
  const character = String(finding?.character || '').trim()
  const segments = vm.parsed.segments
  let segmentIndex = -1, actionIndex = -1
  for (const [index, segment] of segments.entries()) {
    if (character && segment.character !== character) continue
    const match = segment.actions.findIndex(action => [action.text, action.method, action.definition?.label].some(value => name && String(value || '').toLowerCase() === name))
    if (match >= 0) { segmentIndex = index; actionIndex = match; break }
    if (character && segmentIndex < 0) segmentIndex = index
  }
  const segment = segments[segmentIndex]
  const line = Number(finding?.line || finding?.lineNumber || /(?:line|行)\s*(\d+)/iu.exec(finding?.path || '')?.[1])
  const lines = vm.content.split('\n')
  const offset = Number.isInteger(line) && line > 0 && line <= lines.length ? lines.slice(0, line - 1).reduce((sum, text) => sum + text.length + 1, 0) : -1
  const range = segment?.actions[actionIndex] || (offset >= 0 ? { from: offset, to: offset + lines[line - 1].length } : segment)
  if (!range) return false
  if (segment) { vm.selectSegment(segmentIndex); if (actionIndex >= 0) vm.selectAction(actionIndex) }
  if (editorView.value === 'visual') editorView.value = 'split'
  await nextTick()
  code.value?.focusRange(range.from, range.to)
  return true
}
function getAssistantSnapshot() {
  const action = vm.segment?.actions[vm.selectedAction]
  return {
    document: { id: docId.value, revision: revision.value, format: 'txt', fileName: fileName.value, content: vm.content, dirty: vm.dirty },
    team: { characters: [...new Set(vm.parsed.segments.map(item => item.character))] },
    context: props.strategyContext || { dataSource: props.dataSource, moongazerUid: props.moongazerUid },
    diagnostics: vm.diagnostics,
    focus: { character: vm.segment?.character || '', actionName: action?.text || '' },
  }
}
function applyAssistantSuggestion() { message.info('请先将 TXT 转为 JSON，再应用微调建议。'); return false }

// 统一状态事件让工作台顶栏无需了解 TXT 编辑器内部的响应式字段。
function emitState() {
  const editorDom = code.value?.$el?.querySelector?.('.cm-editor')
  const editor = editorDom && EditorView.findFromDOM(editorDom)
  emit('state-change', {
    fileName: fileName.value,
    localPath: vm.path,
    format: 'txt',
    dirty: Boolean(vm.dirty),
    saving: Boolean(vm.busy || vm.saveOpen),
    canSave: Boolean(vm.catalogReady && !vm.loading && !vm.busy && !vm.errors.length),
    busy: Boolean(vm.busy || vm.loading),
    canUndo: Boolean(editor && undoDepth(editor.state)),
    canRedo: Boolean(editor && redoDepth(editor.state)),
    errorCount: vm.errors.length,
    warningCount: vm.warnings.length,
  })
}

watch([() => vm.content, fileName], () => { revision.value++ }, { flush: 'sync' })
watch([revision, docId, () => vm.dirty, () => vm.catalogReady, () => vm.loading, () => vm.busy, () => vm.saveOpen, () => vm.diagnostics, () => vm.activeIndex, () => vm.selectedAction, code], emitState, { immediate: true, flush: 'post' })

// 工作台契约只暴露动作，不暴露内部 vm，避免外层依赖 TXT 实现细节。
defineExpose({
  openFile: vm.openFile,
  loadExternalContent,
  newDocument: vm.newDocument,
  save,
  undo: () => code.value?.undo(),
  redo: () => code.value?.redo(),
  openAuxDrawer,
  convertToJson,
  importFile,
  exportFile: vm.download,
  locateFinding,
  getAssistantSnapshot,
  applyAssistantSuggestion,
})
</script>

<style scoped>
/* 工作区沿用页面的粉紫色与圆角，层级依靠留白和细边框区分。 */
.txt-workspace { --txt-accent: #704c79; --txt-border: #e9e3ed; color: #3f3349; }
.txt-workspace--embedded { min-height: 0; container-type: inline-size; }
.txt-workspace--embedded .txt-layout { grid-template-columns: minmax(320px, 1fr) minmax(340px, 1.15fr); }
/* 仅文本、仅编排或聊天占用画布时，让可见的编辑区使用全部宽度。 */
.txt-workspace--embedded .txt-layout--single { grid-template-columns: minmax(0, 1fr); }
@container (max-width: 680px) {
  .txt-workspace--embedded .txt-layout { grid-template-columns: minmax(0, 1fr); }
  .txt-workspace--embedded .txt-view-switch { flex-wrap: wrap; }
}
.txt-workspace--embedded .txt-view-switch,
.txt-workspace--embedded .txt-embedded-tools { grid-column: 1 / -1; }
.txt-workspace--embedded .txt-text-status { margin-bottom: 0; }
.txt-embedded-tools { display: flex; align-items: center; justify-content: space-between; gap: 14px; padding: 12px 14px; border: 1px solid #e0cfe4; border-radius: 12px; background: linear-gradient(120deg, #fcf4fd, #fff8fc); }
.txt-embedded-tool-copy { display: grid; gap: 3px; min-width: 0; }
.txt-embedded-tool-copy strong { color: #493454; font-size: 13px; }
.txt-embedded-tool-copy span { color: #6f6478; font-size: 11px; }
.txt-bottom-tabs--drawer { border: 0; box-shadow: none; padding: 0; }
.txt-topbar { display: flex; align-items: center; justify-content: space-between; gap: 20px; margin-bottom: 18px; flex-wrap: wrap; }
.txt-eyebrow { color: #704c79; font-size: 11px; font-weight: 700; letter-spacing: 2px; }
.txt-topbar h2 { font-size: 21px; margin: 5px 0; overflow-wrap: anywhere; }
.txt-topbar p, .txt-hint { color: #6f6478; font-size: 12px; line-height: 1.7; margin: 8px 0; }
.txt-dirty { font-size: 11px; font-weight: 600; color: #704c79; margin-left: 10px; }
.txt-toolbar, .txt-row { display: flex; gap: 8px; align-items: center; flex-wrap: wrap; }
.txt-notice { margin-bottom: 14px; }
.txt-layout { display: grid; grid-template-columns: 200px minmax(320px, 1fr) minmax(340px, 1.15fr); gap: 16px; align-items: start; }
.txt-panel { min-width: 0; background: #fff; border: 1px solid var(--txt-border); border-radius: 16px; padding: 18px; box-shadow: 0 4px 18px #49335504; }
.txt-panel-title { display: flex; align-items: center; justify-content: space-between; gap: 10px; margin-bottom: 14px; }
.txt-panel-title > span { font-size: 11px; color: #6f6478; }
.txt-files { grid-row: span 3; position: sticky; top: 16px; }
.txt-files--collapsed { width: 74px; padding-inline: 9px; }.txt-files--collapsed .txt-panel-title { justify-content: center; }
.txt-file-list { margin-top: 12px; max-height: 560px; overflow: auto; }
.txt-file { width: 100%; border: 0; background: transparent; text-align: left; padding: 12px 8px; border-radius: 10px; cursor: pointer; display: grid; grid-template-columns: 25px 1fr; gap: 6px; margin-bottom: 4px; }
.txt-file > span { font-size: 11px; color: #704c79; border: 1px solid #ddcce1; border-radius: 3px; align-self: start; padding: 2px; }
.txt-file strong { font-size: 12px; overflow-wrap: anywhere; font-weight: 500; }
.txt-file small { grid-column: 2; color: #6f6478; font-size: 11px; }
.txt-file:hover, .txt-file.selected { background: #f7f0f8; color: #704c79; }
.txt-new-character { display: flex; gap: 8px; margin-bottom: 12px; }
.txt-new-character > :first-child { flex: 1; min-width: 0; }
.txt-segments { display: flex; flex-wrap: wrap; gap: 6px; max-height: 160px; overflow: auto; margin: 10px 0; }
.txt-segments button { display: inline-flex; align-items: center; gap: 7px; border: 1px solid var(--txt-border); background: #fcfafd; border-radius: 8px; padding: 8px; cursor: pointer; font-size: 12px; }
.txt-segments button.active { background: #f3e7f5; border-color: #c699cf; color: #704c79; }
.txt-segments button.invalid { border-style: dashed; border-color: #dfa5a5; }
.txt-segments small { color: #6f6478; font-size: 11px; }
.txt-segments em { color: #6f6478; font-size: 11px; font-style: normal; }
.txt-round-control { display: flex; gap: 7px; align-items: center; margin: 16px 0; font-size: 12px; }
.txt-round-control label { flex-shrink: 0; }
.txt-round-control > input { min-width: 65px; }
.txt-actions { max-height: 330px; overflow: auto; margin-bottom: 12px; }
.txt-batch-toolbar { display: flex; align-items: center; gap: 6px; flex-wrap: wrap; margin: 10px 0; padding: 8px 10px; border: 1px solid #dfd0e3; border-radius: 9px; background: #f9f3fb; color: #493d52; }
.txt-batch-toolbar strong { font-size: 12px; margin-right: auto; }
.txt-action { display: flex; align-items: flex-start; gap: 8px; border: 1px solid #eee8f0; background: #fcfafc; padding: 10px; border-radius: 9px; margin-bottom: 7px; flex-wrap: wrap; cursor: pointer; }
.txt-action.active { border-color: #bc91c7; background: #fbf3fc; }
.txt-action-number { font-size: 11px; color: #6f6478; }
.txt-action-label { flex: 1; min-width: 110px; display: grid; gap: 4px; }
.txt-action-label strong { font-size: 12px; font-weight: 500; }
.txt-action code { font-size: 12px; color: #67536f; overflow-wrap: anywhere; }
.txt-action-tools { display: flex; margin-left: auto; flex-basis: 100%; justify-content: flex-end; }
.txt-action-tools :deep(.ant-btn) { font-size: 11px; padding-inline: 4px; }
.txt-action-library { margin-top: 18px; border-top: 1px solid #f0eaf3; padding-top: 12px; }
.txt-action-library h4 { margin: 0 0 10px; font-size: 12px; }.txt-action-library h4 small { font-weight: 400; color: #6f6478; margin-left: 8px; font-size: 11px; }
.txt-action-buttons { display: grid; grid-template-columns: repeat(3, 1fr); gap: 6px; max-height: 186px; overflow: auto; }
.txt-action-buttons button { border: 1px solid #ede6f0; background: #fff; border-radius: 7px; padding: 7px 4px; font-size: 11px; cursor: pointer; display: grid; gap: 2px; }
.txt-action-buttons button:hover { background: #f7eef9; border-color: #caa6d2; }
.txt-action-buttons code { font-size: 11px; color: #67536f; }
.txt-text-status { display: flex; gap: 16px; font-size: 11px; color: #6f6478; margin-top: 12px; }.error { color: #a83e4b; }.success { color: #356b4c; }
.txt-library { grid-column: 2 / 4; }
.txt-snippets { display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); gap: 12px; max-height: 410px; overflow: auto; }
.txt-snippet { border: 1px solid #eee7f1; border-radius: 10px; padding: 14px; background: linear-gradient(140deg, #fdfafd, #fff); }
.txt-snippet strong { font-size: 12px; }.txt-snippet p { font-size: 11px; line-height: 1.6; color: #6f6478; min-height: 34px; }
.txt-snippet code { display: block; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 52px; overflow: auto; font-size: 11px; color: #67536f; background: #f8f3fa; border-radius: 6px; padding: 8px; margin: 10px 0; }
.txt-snippet small { font-size: 11px; color: #6f6478; }.txt-chip { font-size: 11px; color: #704c79; background: #f3eaf6; border-radius: 4px; margin-left: 7px; padding: 2px 5px; }
.txt-bottom { grid-column: 2; }.txt-diagnostics { grid-column: 3; }
.txt-preview { max-height: 260px; overflow: auto; }.txt-preview > div { display: grid; grid-template-columns: 20px auto 1fr; gap: 8px; padding: 9px 0; border-bottom: 1px dashed #eee4f1; font-size: 11px; }.txt-preview span { color: #6f6478; }.txt-preview code { overflow-wrap: anywhere; color: #67536f; }
.txt-diagnostics ul { padding: 0; margin: 0; max-height: 280px; overflow: auto; list-style: none; }.txt-diagnostics li { margin: 0 0 8px; font-size: 11px; }.txt-diagnostics li.warning { color: #704c79; }.txt-diagnostics li button:not(.ant-btn) { border: 0; padding: 8px 0; background: transparent; color: inherit; text-align: left; cursor: pointer; display: grid; gap: 4px; }.txt-diagnostics li span { line-height: 1.6; }
.txt-code-preview { display: block; background: #f7f3f9; padding: 12px; border-radius: 8px; white-space: pre-wrap; overflow-wrap: anywhere; max-height: 180px; overflow: auto; font-size: 12px; }
.txt-timings { display: flex; gap: 12px; flex-wrap: wrap; margin-bottom: 15px; max-height: 160px; overflow: auto; }.txt-timings label { display: grid; gap: 4px; color: #6f6478; font-size: 11px; }
.txt-mobile-switch { display: none; }
.txt-view-switch { grid-column: 2 / 4; display: flex; align-items: center; justify-content: flex-end; gap: 10px; margin-top: -4px; color: #6f6478; font-size: 11px; }.txt-bottom-tabs { grid-column: 2 / 4; }.txt-bottom-tabs :deep(.ant-tabs-nav) { margin-bottom: 14px; }
.txt-file:focus-visible, .txt-segments button:focus-visible, .txt-action:focus-visible, .txt-action-buttons button:focus-visible, .txt-diagnostics li button:not(.ant-btn):focus-visible { outline: 2px solid #704c79; outline-offset: 2px; }
.txt-workspace :deep(.ant-btn:focus-visible), .txt-workspace :deep(.ant-radio-button-wrapper:focus-visible) { outline: 2px solid #704c79; outline-offset: 2px; }
@media (max-width: 1200px) { .txt-layout { grid-template-columns: 165px minmax(290px, 1fr) minmax(300px, 1fr); gap: 10px; }.txt-panel { padding: 12px; }.txt-snippets { grid-template-columns: repeat(2, minmax(0, 1fr)); } }
@media (max-width: 900px) { .txt-layout { display: flex; flex-direction: column; }.txt-panel { width: 100%; }.txt-files { position: static; }.txt-files--collapsed { width: 100%; }.txt-file-list { max-height: 160px; }.txt-view-switch { order: 0; width: 100%; justify-content: flex-start; flex-wrap: wrap; }.txt-bottom-tabs { order: 5; }.txt-topbar { gap: 10px; }.txt-topbar h2 { font-size: 18px; }.txt-toolbar { gap: 6px; }.txt-actions { max-height: 400px; }.txt-action-buttons { grid-template-columns: repeat(4, 1fr); }.txt-snippets { max-height: 380px; } }
@media (max-width: 480px) { .txt-snippets { grid-template-columns: 1fr; }.txt-action-buttons { grid-template-columns: repeat(3, 1fr); }.txt-action-tools { flex-basis: 100%; justify-content: flex-end; }.txt-topbar p { font-size: 11px; }.txt-toolbar :deep(.ant-btn) { font-size: 12px; padding-inline: 9px; } }
</style>

<style>

/* 深色玻璃主题：策略面板采用玻璃表面，选中动作采用蓝色高亮。 */
html[data-theme="dark"] .txt-workspace .txt-topbar p,
html[data-theme="dark"] .txt-workspace .txt-panel-title > span,
html[data-theme="dark"] .txt-workspace .txt-action-number,
html[data-theme="dark"] .txt-workspace .txt-action code,
html[data-theme="dark"] .txt-workspace .txt-action-buttons code,
html[data-theme="dark"] .txt-workspace .txt-snippet p,
html[data-theme="dark"] .txt-workspace .txt-preview span,
html[data-theme="dark"] .txt-workspace .txt-preview code {
  color: var(--abgi-text) !important;
}html[data-theme="dark"] .txt-workspace {
  --abgi-surface: #252b38;
  --abgi-surface-2: #2d3444;
  --abgi-field: #353d50;
  --abgi-accent: #7aa2f7;
  --abgi-accent-text: #edf1f7;
  --abgi-text: #edf1f7;
  --abgi-text-secondary: #b8c0d4;
  --abgi-text-muted: rgba(226, 232, 240, 0.68);
  --abgi-border: rgba(226, 232, 240, 0.14);
  --abgi-field-border: rgba(226, 232, 240, 0.2);
  --abgi-separator: rgba(226, 232, 240, 0.1);
  --abgi-accent-soft: rgba(122, 162, 247, 0.18);
  color: var(--abgi-text) !important;
  background: transparent !important;
}
html[data-theme="dark"] .txt-workspace .txt-eyebrow,
html[data-theme="dark"] .txt-workspace .txt-hint,
html[data-theme="dark"] .txt-workspace .txt-file small,
html[data-theme="dark"] .txt-workspace .txt-segments small,
html[data-theme="dark"] .txt-workspace .txt-action-library h4 small,
html[data-theme="dark"] .txt-workspace .txt-text-status,
html[data-theme="dark"] .txt-workspace .txt-snippet small,
html[data-theme="dark"] .txt-workspace .txt-timings label {
  color: var(--abgi-text-secondary) !important;
}
html[data-theme="dark"] .txt-workspace .txt-dirty,
html[data-theme="dark"] .txt-workspace .txt-diagnostics li.warning {
  color: var(--abgi-warning) !important;
}
html[data-theme="dark"] .txt-workspace .txt-panel {
  background: var(--abgi-surface) !important; border-color: var(--abgi-border) !important; box-shadow: none !important; backdrop-filter: blur(20px) saturate(135%);
}
html[data-theme="dark"] .txt-workspace :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: #f3f5fa !important;
}
html[data-theme="dark"] .txt-workspace :is(.ant-input::placeholder, .ant-select-selection-placeholder) {
  color: rgba(226, 232, 240, 0.65) !important;
}
html[data-theme="dark"] .txt-workspace :is(.txt-hint, .txt-panel-title > span, .txt-text-status) {
  color: #c5cad8 !important;
}
/* 编辑器祖先不建立滤镜包含块，保留补全和诊断浮层原有的定位方式。 */
html[data-theme="dark"] .txt-workspace .txt-panel:not(.txt-text) {
  backdrop-filter: blur(20px) saturate(180%) !important;
}
html[data-theme="dark"] .txt-workspace .txt-file,
html[data-theme="dark"] .txt-workspace .txt-diagnostics li button:not(.ant-btn) {
  background: transparent !important;
}
html[data-theme="dark"] .txt-workspace .txt-file > span {
  color: var(--abgi-text) !important; border-color: var(--abgi-border) !important;
}
html[data-theme="dark"] .txt-workspace .txt-file:hover {
  background: var(--abgi-surface-hover) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .txt-workspace .txt-file.selected {
  background: var(--abgi-accent-soft) !important; color: var(--abgi-accent-text) !important; border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .txt-workspace .txt-segments button,
html[data-theme="dark"] .txt-workspace .txt-action-buttons button {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .txt-workspace .txt-segments button.active {
  background: var(--abgi-accent-soft) !important; border-color: var(--abgi-accent) !important; color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .txt-workspace .txt-segments button.invalid {
  border-color: var(--abgi-danger) !important;
}
html[data-theme="dark"] .txt-workspace .txt-action,
html[data-theme="dark"] .txt-workspace .txt-snippet {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .txt-workspace .txt-batch-toolbar {
  border-color: var(--abgi-border) !important; background: var(--abgi-surface-2) !important; color: var(--abgi-text) !important;
}
html[data-theme="dark"] .txt-workspace .txt-action.active {
  border-color: var(--abgi-accent) !important; background: var(--abgi-accent-soft) !important; color: var(--abgi-accent-text) !important;
}
html[data-theme="dark"] .txt-workspace .txt-action-library {
  border-top-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .txt-workspace .txt-action-buttons button:hover {
  background: var(--abgi-surface-hover) !important; border-color: var(--abgi-accent) !important;
}
html[data-theme="dark"] .txt-workspace .error {
  color: var(--abgi-danger) !important;
}
html[data-theme="dark"] .txt-workspace .success {
  color: var(--abgi-success) !important;
}
html[data-theme="dark"] .txt-workspace .txt-snippet code,
html[data-theme="dark"] .txt-workspace .txt-chip {
  color: var(--abgi-text) !important; background: var(--abgi-surface-2) !important;
}
html[data-theme="dark"] .txt-workspace .txt-preview > div {
  border-bottom-color: var(--abgi-separator) !important;
}
html[data-theme="dark"] .txt-workspace .txt-code-preview {
  background: var(--abgi-field) !important;
}
html[data-theme="dark"] .txt-workspace .txt-embedded-tools,
html[data-theme="dark"] .txt-workspace .txt-batch-toolbar { background: var(--abgi-surface-2) !important; border-color: var(--abgi-border) !important; }
html[data-theme="dark"] .txt-workspace .txt-embedded-tool-copy strong,
html[data-theme="dark"] .txt-workspace .txt-topbar h2,
html[data-theme="dark"] .txt-workspace .txt-action-label strong { color: var(--abgi-text) !important; }
html[data-theme="dark"] .txt-workspace .txt-embedded-tool-copy span { color: var(--abgi-text-secondary) !important; }
html[data-theme="dark"] .txt-workspace .txt-action-tools .ant-btn,
html[data-theme="dark"] .txt-workspace .txt-bottom-tabs .ant-tabs-tab { color: var(--abgi-text) !important; }
/* 工作区沿用现有变量，深色玻璃主题同步切换蓝色边线与蓝色强调色。 */
html[data-theme="dark"] .txt-workspace {
  --txt-accent: var(--abgi-accent-text);
  --txt-border: var(--abgi-border);
  background: transparent !important;
}
html[data-theme="dark"] .txt-workspace .txt-file,
html[data-theme="dark"] .txt-workspace .txt-segments button,
html[data-theme="dark"] .txt-workspace .txt-action-buttons button {
  color: var(--abgi-text);
}
/* 策略编辑字段和主操作使用深色输入底与蓝色按钮。 */
html[data-theme="dark"] .txt-workspace :is(.ant-input, .ant-input-affix-wrapper, .ant-input-number, .ant-select-selector) {
  background: var(--abgi-field) !important;
  border-color: var(--abgi-field-border) !important;
  color: var(--abgi-text) !important;
}
/* 保存和执行等主操作沿用蓝色强调。 */
html[data-theme="dark"] .txt-workspace .ant-btn-primary:not(:disabled) {
  background: var(--abgi-accent) !important;
  border-color: var(--abgi-accent) !important;
  color: var(--abgi-text) !important;
}
html[data-theme="dark"] .txt-workspace :is(.txt-file, .txt-segments button, .txt-action, .txt-action-buttons button, .txt-diagnostics li button:not(.ant-btn)):focus-visible,
html[data-theme="dark"] .txt-workspace .ant-btn:focus-visible {
  outline-color: var(--abgi-accent-text) !important;
}
/* 抽屉通过 teleport 挂到 body，必须使用全局选择器覆盖其内部浅色面板。 */
html[data-theme="dark"] .txt-aux-drawer .ant-drawer-content,
html[data-theme="dark"] .txt-aux-drawer .ant-drawer-header,
html[data-theme="dark"] .txt-aux-drawer .ant-drawer-body { color: var(--abgi-text) !important; background: var(--abgi-surface-solid) !important; border-color: var(--abgi-border) !important; }
html[data-theme="dark"] .txt-aux-drawer .ant-drawer-title,
html[data-theme="dark"] .txt-aux-drawer .ant-drawer-close { color: var(--abgi-text) !important; }
</style>
