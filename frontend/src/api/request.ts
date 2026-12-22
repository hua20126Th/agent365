import axios, {
    type AxiosRequestConfig,
    type AxiosError,
} from 'axios'

import type { ApiResponse } from '@/types/response'

const requestInstance = axios.create({
    baseURL: import.meta.env.VITE_API_BASE_URL || '/api/v1',
    timeout: 15000,
    headers: {
        'Content-Type': 'application/json',
    },
})

// 请求拦截器：自动携带 JWT
requestInstance.interceptors.request.use(
    (config) => {
        const token = localStorage.getItem('access_token')

        if (token) {
            config.headers.Authorization = `Bearer ${token}`
        }

        return config
    },
    (error) => Promise.reject(error),
)

// 响应错误拦截器
requestInstance.interceptors.response.use(
    (response) => response,
    (error: AxiosError<ApiResponse<unknown>>) => {
        const status = error.response?.status
        const url = error.config?.url || ''

        if (status === 401 && !url.includes('/auth/login')) {
            localStorage.removeItem('access_token')

            window.dispatchEvent(
                new Event('agent365:unauthorized'),
            )
        }

        const responseData = error.response?.data as
            | ApiResponse<unknown>
            | undefined

        const message =
            responseData?.message ||
            error.message ||
            '网络请求失败'

        return Promise.reject(new Error(message))
    },
)

// 统一解包 { code, message, data }
async function request<T>(
    config: AxiosRequestConfig,
): Promise<T> {
    const response = await requestInstance.request<ApiResponse<T>>(
        config,
    )

    const result = response.data

    if (result.code !== 0) {
        throw new Error(result.message || '请求失败')
    }

    if (result.data === null) {
        if (
            config.method &&
            ['POST', 'PUT', 'PATCH', 'DELETE'].includes(
                config.method.toUpperCase(),
            )
        ) {
            return undefined as T
        }

        throw new Error('服务器返回的数据为空')
    }

    return result.data
}

// 下载文件：保留 JWT 请求拦截器，不走 JSON 解包
async function download(url: string): Promise<Blob> {
    const response = await requestInstance.get<Blob>(
        url,
        {
            responseType: 'blob',
            timeout: 120000,
            headers: {
                'Content-Type': undefined,
            },
        },
    )

    const contentType = String(response.headers['content-type'] || '')

    if (contentType.includes('application/json')) {
        const text = await response.data.text()

        try {
            const result = JSON.parse(text) as {
                message?: string
            }

            throw new Error(
                result.message || '文件下载失败',
            )
        } catch (error) {
            if (error instanceof Error) {
                throw error
            }

            throw new Error('文件下载失败')
        }
    }

    return response.data
}

export default {
    get<T>(url: string, config?: AxiosRequestConfig) {
        return request<T>({
            ...config,
            method: 'GET',
            url,
        })
    },

    post<T>(
        url: string,
        data?: unknown,
        config?: AxiosRequestConfig,
    ) {
        return request<T>({
            ...config,
            method: 'POST',
            url,
            data,
        })
    },

    patch<T>(
        url: string,
        data?: unknown,
        config?: AxiosRequestConfig,
    ) {
        return request<T>({
            ...config,
            method: 'PATCH',
            url,
            data,
        })
    },

    put<T>(
        url: string,
        data?: unknown,
        config?: AxiosRequestConfig,
    ) {
        return request<T>({
            ...config,
            method: 'PUT',
            url,
            data,
        })
    },

    delete<T>(url: string, config?: AxiosRequestConfig) {
        return request<T>({
            ...config,
            method: 'DELETE',
            url,
        })
    },

    download,
}