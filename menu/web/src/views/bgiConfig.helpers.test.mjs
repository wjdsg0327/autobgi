import test from 'node:test'
import assert from 'node:assert/strict'

import {
  buildSavePayload,
  configsEqual,
  createDefaultConfig,
  makeTask,
  normalizeConfigResponse,
  validateConfig
} from './bgiConfig.helpers.mjs'

test('normalizeConfigResponse keeps repeated task names and fills current defaults', () => {
  const result = normalizeConfigResponse({
    data: {
      config: {
        name: '夜间流程',
        nextTaskId: 'two',
        tasks: [
          { id: 'one', name: '领取邮件', enabled: true },
          { id: 'two', name: '领取邮件', enabled: false }
        ],
        settings: { partyName: '主队' }
      },
      revision: 'abc'
    }
  })

  assert.equal(result.config.tasks[1].name, '领取邮件')
  assert.equal(result.config.settings.partyName, '主队')
  assert.equal(result.config.settings.autoBossRunCount, 1)
  assert.equal(result.revision, 'abc')
})

test('buildSavePayload copies task and setting values without leaking references', () => {
  const config = createDefaultConfig('测试')
  config.tasks.push(makeTask('合成树脂'))
  config.settings.secretTreasureObjects.push('摩拉')
  const payload = buildSavePayload('测试', config, 'rev')

  payload.config.tasks[0].name = '已改名'
  payload.config.settings.secretTreasureObjects.push('布匹')
  assert.equal(config.tasks[0].name, '合成树脂')
  assert.deepEqual(config.settings.secretTreasureObjects, ['摩拉'])
  assert.equal(payload.originalName, '测试')
  assert.equal(payload.revision, 'rev')
})

test('buildSavePayload accepts reactive proxy-like configs', () => {
  const config = createDefaultConfig('响应式配置')
  config.tasks.push(makeTask('自动秘境'))
  const reactiveLikeConfig = new Proxy(config, {})
  const payload = buildSavePayload('响应式配置', reactiveLikeConfig)

  assert.equal(payload.config.name, '响应式配置')
  assert.equal(payload.config.tasks[0].name, '自动秘境')
  assert.notEqual(payload.config, config)
})

test('validateConfig rejects disabled start task and invalid numeric fields', () => {
  const config = createDefaultConfig('测试')
  config.tasks = [{ id: 'one', name: '领取邮件', enabled: false }]
  config.nextTaskId = 'one'
  assert.equal(validateConfig(config), '起始任务必须处于开启状态')

  config.nextTaskId = ''
  config.settings.leyLineRunCount = -1
  assert.equal(validateConfig(config), '地脉花刷取次数不能为负数')
})

test('configsEqual compares normalized editor state', () => {
  const left = createDefaultConfig('A')
  const right = createDefaultConfig('A')
  assert.equal(configsEqual(left, right), true)
  right.settings.partyName = '队伍'
  assert.equal(configsEqual(left, right), false)
})
