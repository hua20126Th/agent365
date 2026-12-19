import {
    createRouter,
    createWebHistory,
} from 'vue-router'

import AdminLayout from '@/layouts/AdminLayout.vue'
import Login from '@/views/auth/Login.vue'
import Register from '@/views/auth/Register.vue'
import Dashboard from '@/views/dashboard/Index.vue'

import { useUserStore } from '@/stores/user'

const Placeholder = {
    template: '<div style="padding: 24px">该模块正在建设中</div>',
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
            path: '/',
            component: AdminLayout,
            redirect: '/dashboard',
            children: [
                {
                    path: 'dashboard',
                    name: 'Dashboard',
                    component: Dashboard,
                },
                {
                    path: 'model-center',
                    name: 'ModelCenter',
                    component: Placeholder,
                },
                {
                    path: 'knowledge',
                    name: 'Knowledge',
                    component: Placeholder,
                },
                {
                    path: 'agents',
                    name: 'Agents',
                    component: Placeholder,
                },
                {
                    path: 'workflow',
                    name: 'Workflow',
                    component: Placeholder,
                },
                {
                    path: 'tenant',
                    name: 'Tenant',
                    component: Placeholder,
                },
                {
                    path: 'system',
                    name: 'System',
                    component: Placeholder,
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

    if (to.meta.public) {
        if (userStore.token) {
            await userStore.initialize()

            if (userStore.isAuthenticated) {
                return '/dashboard'
            }
        }

        return true
    }

    if (!userStore.token) {
        return {
            path: '/login',
            query: {
                redirect: to.fullPath,
            },
        }
    }

    await userStore.initialize()

    if (!userStore.isAuthenticated) {
        return {
            path: '/login',
            query: {
                redirect: to.fullPath,
            },
        }
    }

    return true
})

export default router