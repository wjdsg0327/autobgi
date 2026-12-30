import test from 'node:test'
import assert from 'node:assert/strict'

import {
  isValidActionName,
  splitActionCommands,
  splitActionCommandsStrict,
  validateActionCommands,
  validateSingleCommand,
  validateConditionExpression,
  conditionUsesImplicitCharacter,
  conditionAlwaysFalse,
  strategyHasExecutableCheck,
  extractConditionFunctionNames,
  STRATEGY_TEMPLATES
} from './combatStrategySchema.mjs'
import { normalizeConditionExpression } from './combatStrategyConditions.mjs'
import { validateGeneratedCombatStrategy } from './combatStrategyGenerated.mjs'

test('isValidActionName follows BetterGI action name rules', () => {
  assert.equal(isValidActionName('胡桃-元素爆发'), true)
  assert.equal(isValidActionName('HuTao-Q'), true)
  assert.equal(isValidActionName(''), false)
  assert.equal(isValidActionName('q-ready'), false)
  assert.equal(isValidActionName('123'), false)
  assert.equal(isValidActionName('a b'), false)
  assert.equal(isValidActionName('a,b'), false)
})

test('splitActionCommandsStrict rejects nested and unbalanced parens', () => {
  assert.deepEqual(splitActionCommandsStrict('e,attack(2),check').commands, ['e', 'attack(2)', 'check'])
  assert.equal(splitActionCommandsStrict('e,,q').error, '动作指令之间不能出现空项')
  assert.equal(splitActionCommandsStrict('e,').error, '动作指令末尾不能使用逗号')
  assert.equal(splitActionCommandsStrict('e((2))').error, '动作指令不支持嵌套括号')
  assert.equal(splitActionCommandsStrict('e(2').error, '动作指令括号不匹配')
})

test('splitActionCommands stays tolerant for chip display', () => {
  assert.deepEqual(splitActionCommands('e,attack(2),check'), ['e', 'attack(2)', 'check'])
  assert.deepEqual(splitActionCommands(''), [])
})

test('validateSingleCommand mirrors backend argument rules', () => {
  assert.equal(validateSingleCommand('e'), null)
  assert.equal(validateSingleCommand('e(hold,wait)'), null)
  assert.equal(validateSingleCommand('e(fast,wait)'), 'e(fast,wait) 中 fast 会忽略 wait，二者不能同时使用')
  assert.equal(validateSingleCommand('e(hold,hold)'), 'e(hold,hold) 的参数 hold 不能重复')
  assert.equal(validateSingleCommand('Q'), '指令名区分大小写，请将 "Q" 改为 "q"')
  assert.equal(validateSingleCommand('fly'), '不支持的指令 "fly"')
  assert.equal(validateSingleCommand('q()'), '指令 q() 不能使用空括号')
  assert.equal(validateSingleCommand('q'), null)
  assert.equal(validateSingleCommand('attack(0)'), null)
  assert.equal(validateSingleCommand('attack(-1)'), 'attack(-1) 的持续时间不能小于 0')
  assert.equal(validateSingleCommand('wait(abc)'), 'wait(abc) 的持续时间必须是有限数字')
  assert.equal(validateSingleCommand('walk(x,0.2)'), 'walk(x,0.2) 的方向只能是 w、a、s、d')
  assert.equal(validateSingleCommand('w(0.2)'), null)
  assert.equal(validateSingleCommand('w()'), '指令 w() 不能使用空括号')
  assert.equal(validateSingleCommand('mousedown(purple)'), 'mousedown(purple) 的鼠标按键只能是 left、right、middle')
  assert.equal(validateSingleCommand('moveby(100)'), 'moveby(100) 必须填写 x、y 两个整数')
  assert.equal(validateSingleCommand('moveby(2147483648,0)'), 'moveby(2147483648,0) 的 x 坐标必须是 32 位整数')
  assert.equal(validateSingleCommand('scroll(1)'), null)
  assert.equal(validateSingleCommand('keypress(VK_1)'), null)
  assert.equal(validateSingleCommand('keypress(V K)'), 'keypress(V K) 的按键名只能包含英文字母、数字和下划线')
  assert.equal(validateSingleCommand('after(1)'), null)
  assert.equal(validateSingleCommand('verticalscroll(-1)'), null)
})

test('validateActionCommands collects per-command errors', () => {
  const result = validateActionCommands('e,wait(0.5),badcmd,check')
  assert.deepEqual(result.commands, ['e', 'wait(0.5)', 'badcmd', 'check'])
  assert.equal(result.errors.length, 1)
  assert.equal(result.errors[0].command, 'badcmd')

  assert.deepEqual(validateActionCommands('  ').errors.length, 1)
  assert.equal(validateActionCommands('e').errors.length, 0)
})

test('validateConditionExpression matches backend condition rules', () => {
  assert.deepEqual(validateConditionExpression('q-ready() && since() > 12').errors, [])
  assert.equal(validateConditionExpression('a == b').errors.length, 1)
  assert.equal(validateConditionExpression('a & b').errors.length, 1)
  assert.equal(validateConditionExpression('foo(1)').errors[0], '未知条件函数 foo')
  assert.equal(validateConditionExpression('Q-ready()').errors[0], '条件函数名区分大小写，请使用 q-ready')
  assert.equal(validateConditionExpression('onfield(胡桃)').errors[0], 'onfield 不接收角色参数，它只检查当前动作的 Character')
  assert.equal(validateConditionExpression('in-party(钟离)').errors.length, 0)
  assert.equal(validateConditionExpression('in-party()').errors.length, 1)
  assert.equal(validateConditionExpression('(q-ready()').errors[0], '条件表达式括号不匹配')
  assert.equal(validateConditionExpression('count(a,,b)').errors.length, 1)
  assert.equal(validateConditionExpression('since(a,b)').errors.length, 1)

  // 角色参数校验：伪角色名报错、目录外角色告警
  const pseudo = validateConditionExpression('in-party(通用)')
  assert.equal(pseudo.errors.length, 1)
  const unknown = validateConditionExpression('in-party(玛拉妮)', { knownCharacters: new Set(['钟离']) })
  assert.deepEqual(unknown.errors, [])
  assert.equal(unknown.warnings.length, 1)

  // since/count 引用不存在的动作名时给出告警
  const missingTarget = validateConditionExpression('count(不存在的动作) = 0', { actionNames: new Set(['胡桃-q']) })
  assert.deepEqual(missingTarget.errors, [])
  assert.equal(missingTarget.warnings.length, 1)
  // 数字优先级与表达式目标是合法引用
  assert.deepEqual(validateConditionExpression('count(900000) > 0', { actionNames: new Set() }).warnings, [])
  assert.deepEqual(validateConditionExpression('count(900000+10) > 0', { actionNames: new Set() }).warnings, [])

  // 新版本函数（onfield/min/max/last-check）已默认开放，不产生额外告警
  assert.equal(validateConditionExpression('onfield()').errors.length, 0)
  assert.equal(validateConditionExpression('min(since(a), since(b)) > 3').errors.length, 0)
  assert.equal(validateConditionExpression('last-check() > 3').errors.length, 0)
})

test('conditionUsesImplicitCharacter detects argument-less character conditions', () => {
  assert.equal(conditionUsesImplicitCharacter('e-ready()'), true)
  assert.equal(conditionUsesImplicitCharacter('e-ready(胡桃)'), false)
  assert.equal(conditionUsesImplicitCharacter('e-ready (胡桃)'), false)
  assert.equal(conditionUsesImplicitCharacter('onfield()'), true)
  assert.equal(conditionUsesImplicitCharacter('onfield(胡桃)'), true)
  assert.equal(conditionUsesImplicitCharacter('since() > 5'), false)
  assert.equal(conditionUsesImplicitCharacter('q-ready() || e-ready(钟离)'), true)
})

test('conditionAlwaysFalse folds obvious constants only', () => {
  assert.equal(conditionAlwaysFalse('false'), true)
  assert.equal(conditionAlwaysFalse('!true'), true)
  assert.equal(conditionAlwaysFalse('false && q-ready()'), true)
  assert.equal(conditionAlwaysFalse('false || q-ready()'), false)
  assert.equal(conditionAlwaysFalse('since() > 5'), false)
  assert.equal(conditionAlwaysFalse('(false)'), true)
  assert.equal(conditionAlwaysFalse('((false)) && (true)'), true)
})

test('strategyHasExecutableCheck requires a schedulable check command', () => {
  assert.equal(strategyHasExecutableCheck([{ Action: 'e,check', Condition: { Expression: 'true' }, MorePriorities: [] }]), true)
  assert.equal(strategyHasExecutableCheck([{ Action: 'e', Condition: { Expression: 'true' }, MorePriorities: [] }]), false)
  assert.equal(
    strategyHasExecutableCheck([
      { Action: 'check', Condition: { Expression: 'false' }, MorePriorities: [{ Expression: 'since() > 5', Priority: 9000 }] }
    ]),
    true
  )
  assert.equal(strategyHasExecutableCheck([{ Action: 'check', Condition: { Expression: 'false' }, MorePriorities: [] }]), false)
  assert.equal(strategyHasExecutableCheck([]), false)
})

test('extractConditionFunctionNames collects nested calls', () => {
  const names = extractConditionFunctionNames('min(since(a), count(b)) > 3')
  assert.deepEqual([...names].sort(), ['count', 'min', 'since'])
})

test('strategy templates produce valid actions', () => {
  for (const template of STRATEGY_TEMPLATES) {
    const actions = template.build(template.requiresCharacter ? '钟离' : '')
    assert.ok(actions.length > 0, template.key)
    for (const action of actions) {
      assert.ok(action.Name, `${template.key} name`)
      assert.deepEqual(validateActionCommands(action.Action).errors, [], `${template.key} commands`)
      const conditionResult = validateConditionExpression(action.Condition, {
        actionNames: new Set(actions.map((item) => item.Name.toLowerCase()))
      })
      assert.deepEqual(conditionResult.errors, [], `${template.key} condition: ${action.Condition}`)
      for (const priority of action.MorePriorities ?? []) {
        assert.deepEqual(
          validateConditionExpression(priority.Expression, {
            actionNames: new Set(actions.map((item) => item.Name.toLowerCase()))
          }).errors,
          [],
          `${template.key} more priority`
        )
      }
    }
  }
})

// 条件函数参数必须按签名和返回类型校验，修复仅允许安全的 AST 级改写。
test('condition signatures, numeric arguments, and safe normalization', () => {
  for (const expression of ['low-hp(1)', 'low-hp(0.5)']) {
    const result = validateConditionExpression(expression)
    assert.ok(result.errors.some((error) => error.includes('low-hp()')))
    assert.equal(normalizeConditionExpression(expression, { actionCharacter: '沃雅妮莎' }).expression, expression)
  }
  assert.deepEqual(validateConditionExpression('low-hp()').errors, [])
  const sameCharacter = normalizeConditionExpression('low-hp(沃雅妮莎)', { actionCharacter: '沃雅妮莎' })
  assert.equal(sameCharacter.expression, 'low-hp()')
  assert.ok(sameCharacter.warnings.length)
  assert.equal(normalizeConditionExpression('low-hp(钟离)', { actionCharacter: '沃雅妮莎' }).expression, 'low-hp(钟离)')
  assert.equal(normalizeConditionExpression('low-hp(沃雅妮莎)').expression, 'low-hp(沃雅妮莎)')

  for (const expression of ['min()', 'min(1)', 'min(1,2,3)', 'min(true, low-hp())']) {
    assert.ok(validateConditionExpression(expression).errors.length, expression)
  }
  assert.deepEqual(validateConditionExpression('min(1, 2)').errors, [])
  assert.deepEqual(validateConditionExpression('max(since(A), since(B))').errors, [])
  for (const expression of ['battle-time (5)', 'battle-time (5, false)']) {
    assert.deepEqual(validateConditionExpression(expression).errors, [])
    assert.equal(normalizeConditionExpression(expression).expression, expression)
  }
  assert.equal(normalizeConditionExpression('battle-time()').expression, 't')
  for (const expression of ['battle-time(true)', 'last-exec(true)', 'count(A, true, false)']) {
    assert.ok(validateConditionExpression(expression).errors.length, expression)
  }
  // 复合布尔节点不可作为数值或动作目标参数。
  for (const expression of ['battle-time(1 > 0)', 'min(!false, 2)', 'count(low-hp())']) {
    assert.ok(validateConditionExpression(expression).errors.length, expression)
  }
  assert.match(validateConditionExpression('Q-ready()').errors[0], /区分大小写/u)
  assert.equal(normalizeConditionExpression('Q-ready()').expression, 'q-ready()')
  assert.ok(validateConditionExpression('in-party(通用)').errors[0].includes('伪角色'))
})

test('generated strategy validates known and pseudo characters and Int32 indices', () => {
  const create = (character, index = 1) => ({
    Info: { PreActions: [] },
    Actions: [{ Name: '动作A', Character: character, Action: 'check', Index: index, Condition: { Expression: 'true' }, MorePriorities: [] }]
  })
  const known = new Set(['钟离'])
  assert.ok(validateGeneratedCombatStrategy(create('玛拉妮'), { knownCharacters: known }).some((error) => error.includes('未知角色')))
  assert.ok(validateGeneratedCombatStrategy(create('通用'), { knownCharacters: known }).some((error) => error.includes('伪角色')))
  assert.ok(validateGeneratedCombatStrategy(create('钟离', 2147483648), { knownCharacters: known }).some((error) => error.includes('32 位整数')))
  assert.deepEqual(validateGeneratedCombatStrategy(create('钟离'), { knownCharacters: known }), [])
  assert.deepEqual(validateGeneratedCombatStrategy(create('任意'), {}), [])
  const invalidPriority = create('钟离')
  invalidPriority.Actions[0].MorePriorities = [{ Expression: 'true', Priority: -2147483649 }]
  assert.ok(validateGeneratedCombatStrategy(invalidPriority, { knownCharacters: known }).some((error) => error.includes('额外优先级')))
  const tooManyPriorities = create('钟离')
  tooManyPriorities.Actions[0].MorePriorities = Array.from({ length: 21 }, () => ({ Expression: 'true', Priority: 1 }))
  assert.ok(validateGeneratedCombatStrategy(tooManyPriorities, { knownCharacters: known }).some((error) => error.includes('不能超过 20 条')))
})
