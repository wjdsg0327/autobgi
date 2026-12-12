// useListGroupsCreate.js
// 新增配置组弹窗的 composable。
//
// createGroup 需要调用 useListGroupsPage.loadGroups 刷新列表
// 以及 useListGroupsDetail.openProjectDetail 直接打开新组的详情。
// 这两个依赖由调用方注入，避免反向依赖。

import { ref } from 'vue'
import { message } from 'ant-design-vue'
import { apiMethods } from '@/utils/api'

/**
 * @param {object} [deps]
 * @param {() => Promise<void>} [deps.loadGroups] 列表刷新回调
 * @param {(groupName: string) => Promise<void>} [deps.openProjectDetail] 详情弹窗入口
 */
export const useListGroupsCreate = (deps = {}) => {
  const showCreateGroupModal = ref(false)
  const createGroupName = ref('')
  const creatingGroup = ref(false)

  const openCreateGroupModal = () => {
    createGroupName.value = ''
    showCreateGroupModal.value = true
  }

  const closeCreateGroupModal = () => {
    if (creatingGroup.value) return
    showCreateGroupModal.value = false
  }

  const createGroup = async () => {
    const name = createGroupName.value.trim()
    if (!name) {
      message.warning('请输入配置组名称')
      return
    }

    creatingGroup.value = true
    try {
      const res = await apiMethods.createScriptGroup(name)
      if (res && res.status === 'success') {
        message.success('配置组创建成功')
        showCreateGroupModal.value = false
        if (deps.loadGroups) await deps.loadGroups()
        if (deps.openProjectDetail) await deps.openProjectDetail(name)
      } else {
        message.error(res?.msg || '创建失败')
      }
    } catch (error) {
      message.error(error?.msg || error?.message || '创建失败')
    } finally {
      creatingGroup.value = false
    }
  }

  return {
    showCreateGroupModal,
    createGroupName,
    creatingGroup,
    openCreateGroupModal,
    closeCreateGroupModal,
    createGroup
  }
}

export default useListGroupsCreate
