// useListGroupsDetail.helpers.mjs
// 路径追踪抽屉相关的纯函数。保持与原 ListGroups.vue 行为一致。

/**
 * 把 Map 形式的树节点转换为 ant-design-vue a-tree 所需的 plain object 数组。
 * @param {Map<string, any>} nodeMap
 * @returns {Array<{ title: string, key: string, children?: any[] }>}
 */
export function mapToTreeNodes(nodeMap) {
  return Array.from(nodeMap.values()).map(node => {
    if (node.children instanceof Map) {
      return {
        title: node.title,
        key: node.key,
        children: mapToTreeNodes(node.children)
      }
    }
    return node
  })
}

/**
 * 取一级文件夹的 key（用于 pathing 树默认展开）。
 * @param {Array<{ folderName: string }>} routes
 * @returns {string[]}
 */
export function getTopLevelFolderKeys(routes) {
  return Array.from(new Set(
    routes
      .map(route => route.folderName ? route.folderName.split('\\').filter(Boolean)[0] : '')
      .filter(Boolean)
      .map(folder => `folder:${folder}`)
  ))
}
