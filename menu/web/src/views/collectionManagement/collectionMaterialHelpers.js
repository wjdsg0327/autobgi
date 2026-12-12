// 采集管理页面的物品分类、扁平化和统计逻辑按业务域集中维护。
export const getItemTagColor = (itemName) => {
  const colorMap = {
    '琉鳞石': 'red',
    '绯樱绣球': 'pink',
    '云岩裂叶': 'green',
    '薄荷': 'cyan',
    '甘甘花': 'lime',
    '铁块': 'default',
    '月莔虫': 'orange',
    '夏槲果': 'green',
    '宿影花': 'purple',
    '树莓': 'red',
    '青蛙': 'blue',
    '海蓝蟹': 'geekblue',
    '薄红蟹': 'volcano',
    '白灵果': 'lime',
    '鸟蛋': 'gold',
    '蜜桃': 'magenta',
    '蝶蝶': 'blue',
    '蜜蟹': 'orange'
  }
  return colorMap[itemName] || 'blue'
}

// 将 Item 扁平化（支持旧格式扁平 map 和新格式按分类的 map）
export const flattenItems = (items) => {
  if (!items || typeof items !== 'object') return {}

  const flat = {}

  Object.entries(items).forEach(([key, val]) => {
    if (val && typeof val === 'object' && !Array.isArray(val)) {
      // 可能是分类下的物品列表
      Object.entries(val).forEach(([subName, subCount]) => {
        const cnt = Number(subCount) || 0
        if (!flat[subName]) flat[subName] = 0
        flat[subName] += cnt
      })
    } else {
      const cnt = Number(val) || 0
      if (!flat[key]) flat[key] = 0
      flat[key] += cnt
    }
  })

  return flat
}

// 计算每日总采集量（兼容扁平或按分类的 Item）
export const calculateDailyTotal = (items) => {
  const flat = flattenItems(items)
  return Object.values(flat).reduce((sum, count) => sum + (Number(count) || 0), 0)
}

// 按数量排序物品（先扁平化再排序）
export const sortedItems = (items) => {
  const flat = flattenItems(items)
  return Object.fromEntries(
    Object.entries(flat).sort((a, b) => (b[1] || 0) - (a[1] || 0))
  )
}

// 将 items 按分类分组，若原数据已按分类返回原结构；若为扁平结构则放到默认分类 '采集'
export const groupItemsByCategory = (items) => {
  if (!items || typeof items !== 'object') return {}

  // 检查是否有分类结构（value 为 object 且非数组）
  let hasCategory = false
  Object.values(items).forEach(v => {
    if (v && typeof v === 'object' && !Array.isArray(v)) {
      hasCategory = true
    }
  })

  const groups = {}
  if (hasCategory) {
    Object.entries(items).forEach(([cat, val]) => {
      groups[cat] = {}
      if (val && typeof val === 'object') {
        Object.entries(val).forEach(([name, cnt]) => {
          groups[cat][name] = Number(cnt) || 0
        })
      }
    })
  } else {
    // 扁平数据归为默认分类
    groups['采集'] = {}
    Object.entries(items).forEach(([name, cnt]) => {
      groups['采集'][name] = Number(cnt) || 0
    })
  }

  return groups
}

// 将对象转换为按数量排序的 [name,count] 数组
export const sortedEntries = (obj) => {
  return Object.entries(obj || {}).sort((a, b) => (b[1] || 0) - (a[1] || 0))
}

// 根据用户指定顺序对分类排序：蒙德-璃月-稻妻-枫丹-纳塔-挪德，其它放后面
export const getSortedCategoryEntries = (items) => {
  const groups = groupItemsByCategory(items)
  const entries = Object.entries(groups)

  const regionOrder = ["通用","肉类","其他",'蒙德', '璃月', '稻妻', "须弥",'枫丹', '纳塔', '挪德']

  const getRank = (cat) => {
    for (let i = 0; i < regionOrder.length; i++) {
      if (cat && cat.indexOf(regionOrder[i]) !== -1) return i
    }
    // 次优规则：特产也归到对应地区（例如 '蒙德特产' 包含 '蒙德'）
    for (let i = 0; i < regionOrder.length; i++) {
      if (cat && cat.indexOf(regionOrder[i].replace(/.$/, '')) !== -1) return i
    }
    return regionOrder.length + 1
  }

  entries.sort((a, b) => {
    const ra = getRank(a[0])
    const rb = getRank(b[0])
    if (ra !== rb) return ra - rb
    // 同一 rank 的按中文名称排序，保证稳定性
    return a[0].localeCompare(b[0], 'zh-Hans-CN')
  })

  return entries
}

// 计算总采集量（兼容分类格式）
export const calculateTotalItems = (history) => {
  if (!history || !Array.isArray(history) || history.length === 0) return 0
  let total = 0
  history.forEach(record => {
    if (record.Item && typeof record.Item === 'object') {
      const flat = flattenItems(record.Item)
      Object.values(flat).forEach(count => {
        total += (Number(count) || 0)
      })
    }
  })
  return total
}

// 获取所有账户列表
