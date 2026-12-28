
import {
    createRouter,
    createWebHistory,
} from 'vue-router'

import AdminLayout from '@/layouts/AdminLayout.vue'
import Login from '@/views/auth/Login.vue'
import Register from '@/views/auth/Register.vue'
import Dashboard from '@/views/dashboard/Index.vue'
import Providers from '@/views/model-center/Providers.vue'
import Models from '@/views/model-center/Models.vue'
import ChatPlayground from '@/views/model-center/ChatPlayground.vue'
import MCPServers from '@/views/mcp/MCPServers.vue'
import MCPTools from '@/views/mcp/MCPTools.vue'
import MCPExecutions from '@/views/mcp/MCPExecutions.vue'

import { useUserStore } from '@/stores/user'

const Placeholder = {
    template: '<div style="padding: 24px">该模块正在建设中</div>',
}

const Forbidden = {
    template: `
        <div style="
            min-height: 70vh;
            display: flex;
            flex-direction: column;
            align-items: center;
            justify-content: center;
            color: #606266;
        ">
            <div style="font-size: 72px; font-weight: bold; color: #f56c6c;">
                403
            </div>
            <h2>暂无访问权限</h2>
            <p>当前账号没有访问该页面的权限，请联系管理员。</p>
            <button
                style="
                    margin-top: 16px;
                    padding: 10px 24px;
                    border: none;
                    border-radius: 4px;
                    background: #409eff;
                    color: white;
                    cursor: pointer;
                "
                onclick="window.location.href='/dashboard'"
            >
                返回工作台
            </button>
        </div>
    `,
}

const router = createRouter({
    history: createWebHistory(),

    routes: [
        {
            path: '/login',
            name: 'Login',
            component: Login,
            meta: { public: true },
        },
        {
            path: '/register',
            name: 'Register',
            component: Register,
            meta: { public: true },
        },
        {
            path: '/403',
            name: 'Forbidden',
            component: Forbidden,
            meta: { title: '无权访问' },
        },
        {
            path: '/',
            component: AdminLayout,
            redirect: '/dashboard',
            children: [
                {
                    path: 'dashboard',
                    name: 'Dashboard',
                    component: Dashboard,
                    meta: { title: '工作台' },
                },
                {
                    path: 'model-center',
                    name: 'ModelCenter',
                    component: Providers,
                    meta: {
                        title: '模型供应商',
                        permission: 'model:provider:read',
                    },
                },
                {
                    path: 'model-center/models',
                    name: 'ModelManagement',
                    component: Models,
                    meta: {
                        title: '模型管理',
                        permission: 'model:read',
                    },
                },
                {
                    path: 'knowledge',
                    name: 'Knowledge',
                    component: () => import('@/views/knowledge/KnowledgeBases.vue'),
                    meta: {
                        title: '知识库',
                        permission: 'knowledge:read',
                    },
                },
                {
                    path: 'mcp/servers',
                    name: 'MCPServers',
                    component: MCPServers,
                    meta: {
                        title: 'MCP 工具中心',
                        permission: 'mcp:server:read',
                    },
                },
                {
                    path: 'mcp/servers/:serverId/tools',
                    name: 'MCPTools',
                    component: MCPTools,
                    meta: {
                        title: 'MCP Tool 管理',
                        permission: 'mcp:tool:read',
                    },
                },
                {
                    path: 'mcp/executions',
                    name: 'MCPExecutions',
                    component: MCPExecutions,
                    meta: {
                        title: 'MCP 执行历史',
                        permission: 'mcp:execution:read',
                    },
                },
                {
                    path: 'knowledge/:id',
                    name: 'KnowledgeDetail',
                    component: () => import('@/views/knowledge/KnowledgeBaseDetail.vue'),
                    meta: {
                        title: '知识库详情',
                        permission: 'knowledge:read',
                    },
                },
                {
                    path: 'agents',
                    name: 'Agents',
                    component: Placeholder,
                    meta: {
                        title: 'Agent 管理',
                        permission: 'agent:read',
                    },
                },
                {
                    path: 'workflow',
                    name: 'Workflow',
                    component: Placeholder,
                    meta: { title: 'Workflow' },
                },
                {
                    path: 'tenant',
                    name: 'Tenant',
                    component: Placeholder,
                    meta: { title: '租户管理' },
                },
                {
                    path: 'system',
                    name: 'System',
                    component: Placeholder,
                    meta: { title: '系统设置' },
                },
                {
                    path: 'tenant/users',
                    name: 'TenantUsers',
                    component: () => import('@/views/tenant/Users.vue'),
                    meta: {
                        title: '成员管理',
                        permission: 'user:read',
                    },
                },
                {
                    path: 'tenant/users/:id',
                    name: 'TenantUserDetail',
                    component: () => import('@/views/tenant/UserDetail.vue'),
                    meta: {
                        title: '成员详情',
                        permission: 'user:read',
                    },
                },
                {
                    path: 'tenant/invitations',
                    name: 'TenantInvitations',
                    component: () => import('@/views/tenant/Invitations.vue'),
                    meta: {
                        title: '邀请管理',
                        permission: 'invitation:read',
                    },
                },
                {
                    path: 'tenant/invitations/:id',
                    name: 'TenantInvitationDetail',
                    component: () => import('@/views/tenant/InvitationDetail.vue'),
                    meta: {
                        title: '邀请详情',
                        permission: 'invitation:read',
                    },
                },
                {
                    path: 'invitations/accept',
                    name: 'AcceptInvitation',
                    component: () => import('@/views/tenant/AcceptInvitation.vue'),
                    meta: { title: '接受邀请' },
                },
                {
                    path: 'tenant/roles',
                    name: 'TenantRoles',
                    component: () => import('@/views/tenant/Roles.vue'),
                    meta: {
                        title: '角色管理',
                        permission: 'role:read',
                    },
                },
                {
                    path: 'model-center/playground',
                    name: 'ChatPlayground',
                    component: ChatPlayground,
                    meta: {
                        title: '对话工作台',
                        permission: 'model:invoke',
                    },
                },
            ],
        },
        {
            path: '/:pathMatch(.*)*',
            redirect: '/dashboard',
        },
    ],
})

router.beforeEach(async (to) => {
    const userStore = useUserStore()

    // 公共页面
    if (to.meta.public) {
        if (userStore.token) {
            await userStore.initialize()

            if (userStore.isAuthenticated) {
                return '/dashboard'
            }
        }

        return true
    }

    // 未登录，跳转登录页
    if (!userStore.token) {
        return {
            path: '/login',
            query: {
                redirect: to.fullPath,
            },
        }
    }

    // 恢复登录状态、用户信息和权限
    await userStore.initialize()

    if (!userStore.isAuthenticated) {
        return {
            path: '/login',
            query: {
                redirect: to.fullPath,
            },
        }
    }

    // 检查当前路由所需权限
    const requiredPermission = to.meta.permission as
        | string
        | undefined

    if (
        requiredPermission &&
        !userStore.hasPermission(requiredPermission)
    ) {
        return {
            name: 'Forbidden',
            query: {
                redirect: to.fullPath,
            },
        }
    }

    return true
})

export default router
