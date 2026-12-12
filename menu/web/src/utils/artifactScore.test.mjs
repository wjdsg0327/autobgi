import test from 'node:test'
import assert from 'node:assert/strict'

import {
  normalizeAvatarDamageCalc,
  getBackendArtifactMark,
  normalizeBackendArtifactScore,
  normalizePanelStats,
  summarizeArtifactAttributes,
  artifactScoreLabel,
  artifactPieceScoreLabel
} from './artifactScore.mjs'

test('getBackendArtifactMark resolves avatar level artisMark first', () => {
  const avatar = {
    artisMark: { mark: '220.5', _mark: 220.5 },
    build: { artisMark: { mark: '10', _mark: 10 } }
  }

  assert.deepEqual(getBackendArtifactMark(avatar), avatar.artisMark)
})

test('normalizeBackendArtifactScore maps backend score details for display', () => {
  const avatar = {
    artisMark: {
      mark: '178.4',
      _mark: 178.4,
      markClass: 'SSS',
      classTitle: '胡桃-通用',
      charWeight: { hp: 80, cpct: 100 },
      artis: [
        { name: '魔女的炎之花', level: 20, _mark: 42.25, markClass: 'SS' },
        { name: '魔女常燃之羽', level: 20, mark: '38.1', markClass: 'SS' }
      ]
    }
  }

  assert.deepEqual(normalizeBackendArtifactScore(avatar), {
    totalScore: 178.4,
    pieceCount: 2,
    markClass: 'SSS',
    classTitle: '胡桃-通用',
    charWeight: { hp: 80, cpct: 100 },
    pieces: [
      {
        id: null,
        index: 0,
        name: '魔女的炎之花',
        level: 20,
        score: 42.25,
        markClass: 'SS',
        main: null,
        attrs: []
      },
      {
        id: null,
        index: 1,
        name: '魔女常燃之羽',
        level: 20,
        score: 38.1,
        markClass: 'SS',
        main: null,
        attrs: []
      }
    ]
  })
})

test('normalizeBackendArtifactScore returns an empty display score without backend mark', () => {
  assert.deepEqual(normalizeBackendArtifactScore({}), {
    totalScore: 0,
    pieceCount: 0,
    markClass: '',
    classTitle: '',
    charWeight: {},
    pieces: []
  })
})

test('artifact score labels match page thresholds', () => {
  assert.equal(artifactScoreLabel(201), '顶级')
  assert.equal(artifactScoreLabel(181), '大毕业')
  assert.equal(artifactScoreLabel(171), '小毕业')
  assert.equal(artifactScoreLabel(161), '平民成型')
  assert.equal(artifactScoreLabel(159), '未成型')
})

test('artifact piece labels match miao mark class thresholds', () => {
  assert.equal(artifactPieceScoreLabel(6.9), 'D')
  assert.equal(artifactPieceScoreLabel(13.9), 'C')
  assert.equal(artifactPieceScoreLabel(20.9), 'B')
  assert.equal(artifactPieceScoreLabel(27.9), 'A')
  assert.equal(artifactPieceScoreLabel(34.9), 'S')
  assert.equal(artifactPieceScoreLabel(41.9), 'SS')
  assert.equal(artifactPieceScoreLabel(48.9), 'SSS')
  assert.equal(artifactPieceScoreLabel(55.9), 'ACE')
  assert.equal(artifactPieceScoreLabel(56), 'MAX')
})

test('normalizePanelStats preserves backend base and add values', () => {
  const avatar = {
    panelStats: [
      { key: 'hp', name: '生命值', value: '30000', base: '15000', add: '15000' },
      { key: 'cpct', name: '暴击率', value: '61.4%', base: '5%', add: '56.4%', isPercent: true }
    ]
  }

  assert.deepEqual(normalizePanelStats(avatar), [
    { key: 'hp', name: '生命值', value: '30000', base: '15000', add: '15000', isPercent: false },
    { key: 'cpct', name: '暴击率', value: '61.4%', base: '5%', add: '56.4%', isPercent: true }
  ])
})

test('summarizeArtifactAttributes groups backend sub stats by display key', () => {
  const score = normalizeBackendArtifactScore({
    artisMark: {
      artis: [
        {
          attrs: [
            { key: '暴击率', value: '10.1%', _mark: 20 },
            { key: '攻击力%', value: '5.8%', _mark: 5 }
          ]
        },
        {
          attrs: [
            { key: '暴击率', value: '6.6%', _mark: 12 },
            { key: '攻击力%', value: '11.1%', _mark: 9 }
          ]
        }
      ]
    }
  })

  assert.deepEqual(summarizeArtifactAttributes(score, 2), [
    { key: '暴击率', value: '16.7%', mark: 32 },
    { key: '攻击力%', value: '16.9%', mark: 14 }
  ])
})

test('normalizeAvatarDamageCalc maps damage rows and unsupported message', () => {
  assert.deepEqual(normalizeAvatarDamageCalc({
    dmgCalc: {
      enemyLevel: 103,
      enemyName: '小宝',
      createdBy: '喵喵',
      rows: [{ title: '半血开E重击蒸发', dmg: '120,000', avg: '90,000' }]
    }
  }), {
    rows: [{ title: '半血开E重击蒸发', dmg: '120,000', avg: '90,000', unit: '' }],
    enemyLevel: 103,
    enemyName: '小宝',
    createdBy: '喵喵',
    message: ''
  })

  assert.equal(normalizeAvatarDamageCalc({}).message, '暂无伤害计算规则')
})
