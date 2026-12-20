
<script setup lang="ts">
import { computed, onMounted, reactive, ref } from 'vue'
import { ElMessage, ElMessageBox } from 'element-plus'
import {
  getRoleListApi,
    createRoleApi,
    updateRoleApi,
    deleteRoleApi,
    getPermissionListApi,
    getRolePermissionsApi,
    assignRolePermissionsApi,
} from '@/api/rbac'
import type { Role, Permission } from '@/types/rbac'
import { useUserStore } from '@/stores/user'

const userStore = useUserStore()
const loading = ref(false)
const saving = ref(false)
const actionLoadingId = ref<number | null>(null)

const roles = ref<Role[]>([])
const keyword = ref('')

const dialogVisible = ref(false)
const editingRole = ref<Role | null>(null)

const form = reactive({
  name: '',
  code: '',
  description: '',
})
// ==================== 角色权限配置 ====================

const permissionDialogVisible = ref(false)
const permissionLoading = ref(false)
const permissionSaving = ref(false)

const currentPermissionRole = ref<Role | null>(null)

// 系统全部权限
const permissions = ref<Permission[]>([])

// 当前角色已选择的权限 ID
const selectedPermissionIds = ref<number[]>([])

// 根据 resource 对权限分组
const groupedPermissions = computed(() => {
  const groups = new Map<string, Permission[]>()

  permissions.value.forEach((permission) => {
    const resource = permission.resource || 'other'

    if (!groups.has(resource)) {
      groups.set(resource, [])
    }

    groups.get(resource)!.push(permission)
  })

  return Array.from(groups.entries()).map(([resource, items]) => ({
    resource,
    items,
  }))
})

// 当前是否全部选中
const isAllPermissionsSelected = computed(() => {
  return (
    permissions.value.length > 0 &&
    selectedPermissionIds.value.length === permissions.value.length
  )
})

// 全选框是否半选
const isPermissionIndeterminate = computed(() => {
  return (
    selectedPermissionIds.value.length > 0 &&
    !isAllPermissionsSelected.value
  )
})

// 分组是否全部选中
function isGroupAllSelected(items: Permission[]) {
  return (
    items.length > 0 &&
    items.every((item) => selectedPermissionIds.value.includes(item.id))
  )
}

// 分组是否半选
function isGroupIndeterminate(items: Permission[]) {
  const selectedCount = items.filter((item) =>
    selectedPermissionIds.value.includes(item.id),
  ).length

  return selectedCount > 0 && selectedCount < items.length
}

// 全选 / 取消全选
function toggleAllPermissions(checked: boolean | string | number) {
  selectedPermissionIds.value = checked
    ? permissions.value.map((item) => item.id)
    : []
}

// 分组全选 / 取消全选
function toggleGroupPermissions(
  items: Permission[],
  checked: boolean | string | number,
) {
  const ids = new Set(selectedPermissionIds.value)

  items.forEach((item) => {
    if (checked) {
      ids.add(item.id)
    } else {
      ids.delete(item.id)
    }
  })

  selectedPermissionIds.value = Array.from(ids)
}

// resource 显示名称
function permissionResourceLabel(resource: string) {
  const labels: Record<string, string> = {
    tenant: '租户管理',
    user: '用户管理',
    role: '角色管理',
    department: '部门管理',
    knowledge: '知识库管理',
    model: '模型管理',
    agent: '智能体管理',
    workflow: '工作流管理',
    billing: '计费管理',
    system: '系统管理',
  }

  return labels[resource] || resource
}

// 打开权限配置弹窗
async function openPermissionDialog(row: Role) {
  currentPermissionRole.value = row
  permissionDialogVisible.value = true
  permissionLoading.value = true

  permissions.value = []
  selectedPermissionIds.value = []

  try {
    const [permissionList, rolePermissionData] = await Promise.all([
      getPermissionListApi(),
      getRolePermissionsApi(row.id),
    ])

    permissions.value = permissionList || []

    // 回显角色已有权限
    selectedPermissionIds.value =
      rolePermissionData.permission_ids || []
  } catch (error) {
    ElMessage.error(
      error instanceof Error
        ? error.message
        : '获取角色权限失败',
    )

    permissionDialogVisible.value = false
  } finally {
    permissionLoading.value = false
  }
}

// 保存权限配置
async function handleSavePermissions() {
  if (!currentPermissionRole.value) {
    return
  }

  // 允许清空权限，但必须二次确认
  if (selectedPermissionIds.value.length === 0) {
    try {
      await ElMessageBox.confirm(
        '当前没有选择任何权限，保存后该角色将失去全部权限，确定继续吗？',
        '清空角色权限',
        {
          type: 'warning',
          confirmButtonText: '确认清空',
          cancelButtonText: '取消',
        },
      )
    } catch {
      return
    }
  }

  permissionSaving.value = true

  try {
    await assignRolePermissionsApi(currentPermissionRole.value.id, {
      permission_ids: selectedPermissionIds.value,
    })

    ElMessage.success('角色权限保存成功')

    permissionDialogVisible.value = false
  } catch (error) {
    ElMessage.error(
      error instanceof Error
        ? error.message
        : '角色权限保存失败',
    )
  } finally {
    permissionSaving.value = false
  }
}

function resetForm() {
  form.name = ''
  form.code = ''
  form.description = ''
  editingRole.value = null
}

function openCreateDialog() {
  resetForm()
  dialogVisible.value = true
}

function openEditDialog(row: Role) {
  resetForm()
  editingRole.value = row
  form.name = row.name
  form.code = row.code
  form.description = row.description || ''
  dialogVisible.value = true
}

const filteredRoles = () => {
  const value = keyword.value.trim().toLowerCase()

  if (!value) return roles.value

  return roles.value.filter((role) =>
    [role.name, role.code, role.description]
      .some((item) => item?.toLowerCase().includes(value)),
  )
}

async function loadRoles() {
  loading.value = true

  try {
    roles.value = await getRoleListApi()
  } catch (error) {
    ElMessage.error(
      error instanceof Error ? error.message : '获取角色列表失败',
    )
  } finally {
    loading.value = false
  }
}

async function handleSave() {
  const name = form.name.trim()
  const code = form.code.trim()
  const description = form.description.trim()

  if (!name) {
    ElMessage.warning('请输入角色名称')
    return
  }

  if (!editingRole.value && !/^[a-z][a-z0-9_]{1,99}$/.test(code)) {
    ElMessage.warning('角色编码必须以小写字母开头，只能包含小写字母、数字和下划线，至少2位')
    return
  }

  if (name.length > 100 || description.length > 500) {
    ElMessage.warning('角色名称或描述超出长度限制')
    return
  }

  saving.value = true

  try {
    if (editingRole.value) {
      await updateRoleApi(editingRole.value.id, {
        name,
        description,
      })
      ElMessage.success('角色修改成功')
    } else {
      await createRoleApi({
        name,
        code,
        description,
      })
      ElMessage.success('角色创建成功')
    }

    dialogVisible.value = false
    await loadRoles()
  } catch (error) {
    ElMessage.error(
      error instanceof Error ? error.message : '保存角色失败',
    )
  } finally {
    saving.value = false
  }
}

async function handleToggleStatus(row: Role) {
  const nextStatus = row.status === 1 ? 0 : 1
  const action = nextStatus === 1 ? '启用' : '禁用'

  try {
    await ElMessageBox.confirm(
      `确定要${action}角色「${row.name}」吗？`,
      `${action}角色`,
      {
        type: 'warning',
        confirmButtonText: '确定',
        cancelButtonText: '取消',
      },
    )

    actionLoadingId.value = row.id

    await updateRoleApi(row.id, {
      status: nextStatus,
    })

    ElMessage.success(`${action}成功`)
    await loadRoles()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      ElMessage.error(
        error instanceof Error ? error.message : `${action}失败`,
      )
    }
  } finally {
    actionLoadingId.value = null
  }
}

async function handleDelete(row: Role) {
  try {
    await ElMessageBox.confirm(
      `确定删除角色「${row.name}」吗？删除后，该角色与用户之间的关联以及角色权限关联也会被删除，此操作不可直接恢复。`,
      '删除角色',
      {
        type: 'warning',
        confirmButtonText: '确认删除',
        cancelButtonText: '取消',
        confirmButtonClass: 'el-button--danger',
      },
    )

    actionLoadingId.value = row.id

    await deleteRoleApi(row.id)

    ElMessage.success('角色删除成功')
    await loadRoles()
  } catch (error) {
    if (error !== 'cancel' && error !== 'close') {
      ElMessage.error(
        error instanceof Error ? error.message : '删除角色失败',
      )
    }
  } finally {
    actionLoadingId.value = null
  }
}

function statusLabel(status: number) {
  return status === 1 ? '启用' : status === 0 ? '禁用' : '未知'
}

function statusType(status: number) {
  return status === 1 ? 'success' : status === 0 ? 'info' : 'warning'
}

function formatDate(value?: string) {
  if (!value) return '-'

  const date = new Date(value)

  return Number.isNaN(date.getTime())
    ? value
    : date.toLocaleString()
}

onMounted(loadRoles)
</script>

<template>
  <div class="roles-page">
    <div class="page-header">
      <div>
        <h2>角色管理</h2>
        <p>管理当前企业的角色及其访问权限</p>
      </div>

      <div class="header-actions">
        <el-button :loading="loading" @click="loadRoles">
          <el-icon><Refresh /></el-icon>
          刷新
        </el-button>

        <el-button
          v-if="userStore.hasPermission('role:create')"
          type="primary"
          @click="openCreateDialog"
        >
          <el-icon><Plus /></el-icon>
          新增角色
        </el-button>
      </div>
    </div>

    <el-card shadow="never">
      <div class="toolbar">
        <el-input
          v-model="keyword"
          placeholder="搜索角色名称、编码或描述"
          clearable
          class="search-input"
        >
          <template #prefix>
            <el-icon><Search /></el-icon>
          </template>
        </el-input>
      </div>

      <el-table
        v-loading="loading"
        :data="filteredRoles()"
        row-key="id"
        stripe
        style="width: 100%"
        empty-text="暂无角色数据"
      >
        <el-table-column prop="id" label="ID" width="85" />

        <el-table-column
          prop="name"
          label="角色名称"
          min-width="150"
        />

        <el-table-column
          prop="code"
          label="角色编码"
          min-width="150"
        />

        <el-table-column
          prop="description"
          label="角色描述"
          min-width="220"
          show-overflow-tooltip
        >
          <template #default="{ row }">
            {{ row.description || '-' }}
          </template>
        </el-table-column>

        <el-table-column label="状态" width="100">
          <template #default="{ row }">
            <el-tag :type="statusType(row.status)">
              {{ statusLabel(row.status) }}
            </el-tag>
          </template>
        </el-table-column>

        <el-table-column label="创建时间" min-width="175">
          <template #default="{ row }">
            {{ formatDate(row.created_at) }}
          </template>
        </el-table-column>

        <el-table-column
          label="操作"
          fixed="right"
          width="310"
        >
          <template #default="{ row }">

          <el-button
            v-if="userStore.hasPermission('role:assign')"
            link
            type="primary"
            @click="openPermissionDialog(row)"
          >
            配置权限
          </el-button>

          <el-button
            v-if="userStore.hasPermission('role:update')"
            link
            type="primary"
            @click="openEditDialog(row)"
          >
            编辑
          </el-button>

          <el-button
            v-if="userStore.hasPermission('role:update')"
            link
            :type="row.status === 1 ? 'warning' : 'success'"
            :loading="actionLoadingId === row.id"
            @click="handleToggleStatus(row)"
          >
            {{ row.status === 1 ? '禁用' : '启用' }}
          </el-button>

          <el-button
            v-if="userStore.hasPermission('role:delete')"
            link
            type="danger"
            :loading="actionLoadingId === row.id"
            @click="handleDelete(row)"
          >
            删除
          </el-button>

          </template>
        </el-table-column>
      </el-table>
    </el-card>

    <el-dialog
      v-model="dialogVisible"
      :title="editingRole ? '编辑角色' : '新增角色'"
      width="520px"
      destroy-on-close
    >
      <el-form
        label-width="90px"
        @submit.prevent="handleSave"
      >
        <el-form-item label="角色名称" required>
          <el-input
            v-model="form.name"
            maxlength="100"
            show-word-limit
            placeholder="例如：运营管理员"
          />
        </el-form-item>

        <el-form-item label="角色编码" required>
          <el-input
            v-model="form.code"
            :disabled="!!editingRole"
            maxlength="100"
            placeholder="例如：operation_admin"
          />
          <div class="form-tip">
            创建后不可修改，只允许小写字母、数字和下划线。
          </div>
        </el-form-item>

        <el-form-item label="角色描述">
          <el-input
            v-model="form.description"
            type="textarea"
            :rows="3"
            maxlength="500"
            show-word-limit
            placeholder="请输入角色用途和职责"
          />
        </el-form-item>
      </el-form>

      <template #footer>
        <el-button @click="dialogVisible = false">
          取消
        </el-button>
        <el-button
          type="primary"
          :loading="saving"
          @click="handleSave"
        >
          保存
        </el-button>
      </template>
    </el-dialog>

    <!-- ==================== 角色权限配置弹窗 ==================== -->

    <el-dialog
      v-model="permissionDialogVisible"
      :title="`配置角色权限${currentPermissionRole ? ' - ' + currentPermissionRole.name : ''}`"
      width="850px"
      top="5vh"
      destroy-on-close
    >
      <div
        v-loading="permissionLoading"
        class="permission-container"
      >
        <template v-if="!permissionLoading">
          <div class="permission-toolbar">
            <div>
              <div class="permission-title">
                权限分配
              </div>
              <div class="permission-description">
                勾选该角色允许访问的功能和操作
              </div>
            </div>

            <div class="permission-summary">
              已选择
              <span>{{ selectedPermissionIds.length }}</span>
              /
              {{ permissions.length }}
            </div>
          </div>

          <!-- 全局全选 -->
          <div class="permission-select-all">
            <el-checkbox
              :model-value="isAllPermissionsSelected"
              :indeterminate="isPermissionIndeterminate"
              @change="toggleAllPermissions"
            >
              全选所有权限
            </el-checkbox>
          </div>

          <!-- 权限分组 -->
          <div
            v-if="groupedPermissions.length"
            class="permission-groups"
          >
            <el-card
              v-for="group in groupedPermissions"
              :key="group.resource"
              shadow="never"
              class="permission-group-card"
            >
              <template #header>
                <div class="permission-group-header">
                  <span>
                    {{ permissionResourceLabel(group.resource) }}
                  </span>

                  <el-checkbox
                    :model-value="isGroupAllSelected(group.items)"
                    :indeterminate="isGroupIndeterminate(group.items)"
                    @change="
                      (checked: boolean) =>
                        toggleGroupPermissions(group.items, checked)
                    "
                  >
                    全选
                  </el-checkbox>
                </div>
              </template>

              <el-checkbox-group v-model="selectedPermissionIds">
                <div class="permission-list">
                  <div
                    v-for="permission in group.items"
                    :key="permission.id"
                    class="permission-item"
                  >
                    <el-checkbox :value="permission.id">
                      <div class="permission-item-content">
                        <span class="permission-name">
                          {{ permission.name }}
                        </span>

                        <span class="permission-code">
                          {{ permission.code }}
                        </span>

                        <span
                          v-if="permission.description"
                          class="permission-desc"
                        >
                          {{ permission.description }}
                        </span>
                      </div>
                    </el-checkbox>
                  </div>
                </div>
              </el-checkbox-group>
            </el-card>
          </div>

          <el-empty
            v-else
            description="系统暂无权限数据"
          />
        </template>
      </div>

      <template #footer>
        <el-button
          @click="permissionDialogVisible = false"
        >
          取消
        </el-button>

        <el-button
          type="primary"
          :loading="permissionSaving"
          :disabled="permissionLoading"
          @click="handleSavePermissions"
        >
          保存权限
        </el-button>
      </template>
    </el-dialog>

  </div>
</template>

<style scoped>

/* ==================== 权限配置 ==================== */

.permission-container {
  min-height: 200px;
  max-height: 65vh;
  overflow-y: auto;
}

.permission-toolbar {
  display: flex;
  justify-content: space-between;
  align-items: center;
  margin-bottom: 16px;
}

.permission-title {
  font-size: 16px;
  font-weight: 600;
}

.permission-description {
  margin-top: 5px;
  font-size: 13px;
  color: var(--el-text-color-secondary);
}

.permission-summary {
  color: var(--el-text-color-secondary);
  font-size: 13px;
}

.permission-summary span {
  color: var(--el-color-primary);
  font-weight: 600;
}

.permission-select-all {
  padding: 12px 16px;
  margin-bottom: 14px;
  background: var(--el-fill-color-light);
  border-radius: 6px;
}

.permission-groups {
  display: flex;
  flex-direction: column;
  gap: 14px;
}

.permission-group-card {
  border-radius: 8px;
}

.permission-group-header {
  display: flex;
  justify-content: space-between;
  align-items: center;
  font-weight: 600;
}

.permission-list {
  display: grid;
  grid-template-columns: repeat(2, minmax(0, 1fr));
  gap: 14px 20px;
}

.permission-item {
  min-width: 0;
}

.permission-item-content {
  display: flex;
  flex-direction: column;
  gap: 3px;
  white-space: normal;
}

.permission-name {
  font-size: 13px;
  color: var(--el-text-color-primary);
}

.permission-code {
  font-size: 11px;
  color: var(--el-text-color-secondary);
  word-break: break-all;
}

.permission-desc {
  font-size: 11px;
  color: var(--el-text-color-placeholder);
}

@media (max-width: 768px) {
  .permission-list {
    grid-template-columns: 1fr;
  }
}

.roles-page {
  padding: 4px;
}

.page-header {
  display: flex;
  align-items: center;
  justify-content: space-between;
  margin-bottom: 20px;
}

.page-header h2 {
  margin: 0 0 8px;
  font-size: 22px;
  font-weight: 600;
}

.page-header p {
  margin: 0;
  color: var(--el-text-color-secondary);
  font-size: 13px;
}

.header-actions {
  display: flex;
  gap: 10px;
}

.toolbar {
  display: flex;
  gap: 12px;
  margin-bottom: 18px;
}

.search-input {
  width: 340px;
}

.form-tip {
  margin-top: 5px;
  color: var(--el-text-color-secondary);
  font-size: 12px;
  line-height: 1.5;
}

@media (max-width: 768px) {
  .page-header {
    align-items: flex-start;
    flex-direction: column;
    gap: 14px;
  }

  .header-actions {
    width: 100%;
  }

  .search-input {
    width: 100%;
  }
}
</style>
