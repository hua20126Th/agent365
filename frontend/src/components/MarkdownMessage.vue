
<script setup lang="ts">
import { computed } from 'vue'
import MarkdownIt from 'markdown-it'
import DOMPurify from 'dompurify'
import hljs from 'highlight.js/lib/core'

// 注册常用语言，避免加载整个 highlight.js 语言包
import go from 'highlight.js/lib/languages/go'
import python from 'highlight.js/lib/languages/python'
import javascript from 'highlight.js/lib/languages/javascript'
import typescript from 'highlight.js/lib/languages/typescript'
import json from 'highlight.js/lib/languages/json'
import bash from 'highlight.js/lib/languages/bash'
import sql from 'highlight.js/lib/languages/sql'
import yaml from 'highlight.js/lib/languages/yaml'
import xml from 'highlight.js/lib/languages/xml'
import css from 'highlight.js/lib/languages/css'

import 'highlight.js/styles/github.css'

const props = defineProps<{
    content: string
}>()

const emit = defineEmits<{
    copied: []
}>()

const languages = {
    go,
    python,
    javascript,
    js: javascript,
    typescript,
    ts: typescript,
    json,
    bash,
    shell: bash,
    sh: bash,
    sql,
    yaml,
    yml: yaml,
    xml,
    html: xml,
    css,
}

Object.entries(languages).forEach(([name, language]) => {
    hljs.registerLanguage(name, language)
})

const md = new MarkdownIt({
    html: false,
    linkify: true,
    breaks: true,
    typographer: true,
})

// 外部链接在新窗口打开

const defaultLinkOpen =
    md.renderer.rules.link_open ||
    ((tokens, index, options, _env, self) =>
        self.renderToken(tokens, index, options))

md.renderer.rules.link_open = (
    tokens,
    index,
    options,
    _env,
    self,
) => {
    const token = tokens[index]

    token.attrSet('target', '_blank')
    token.attrSet('rel', 'noopener noreferrer')

    return defaultLinkOpen(tokens, index, options, undefined, self)
}

// 自定义代码块
md.renderer.rules.fence = (tokens, index) => {
    const token = tokens[index]
    const language = token.info.trim().split(/\s+/)[0].toLowerCase()
    const code = token.content

    // 将代码编码到 data 属性，避免特殊字符破坏 HTML
    const encodedCode = encodeURIComponent(code)

    let highlighted = ''

    if (language && hljs.getLanguage(language)) {
        highlighted = hljs.highlight(code, {
            language,
            ignoreIllegals: true,
        }).value
    } else {
        highlighted = md.utils.escapeHtml(code)
    }

    const languageLabel = language || 'text'

    return `
        <div class="markdown-code-block">
            <div class="markdown-code-header">
                <span>${md.utils.escapeHtml(languageLabel)}</span>
                <button
                    type="button"
                    class="markdown-copy-code"
                    data-code="${encodedCode}"
                >复制代码</button>
            </div>
            <pre><code class="hljs">${highlighted}</code></pre>
        </div>
    `
}

const rendered = computed(() => {
    const rawHtml = md.render(props.content || '')

    const safeHtml = DOMPurify.sanitize(rawHtml, {
        USE_PROFILES: {
            html: true,
        },
    })

    return {
        html: safeHtml,
    }
})

async function copyText(text: string) {
    try {
        await navigator.clipboard.writeText(text)
        emit('copied')
    } catch {
        // Clipboard API 不可用时，提示用户
        window.alert('复制失败，请检查浏览器剪贴板权限')
    }
}

async function handleRenderedClick(event: MouseEvent) {
    const target = event.target

    if (!(target instanceof HTMLElement)) {
        return
    }

    const button = target.closest<HTMLButtonElement>(
        'button[data-code]',
    )

    if (!button) return

    try {
        const code = decodeURIComponent(
            button.dataset.code || '',
        )

        await copyText(code)
    } catch {
        window.alert('代码复制失败')
    }
}

async function copyMessage() {
    await copyText(props.content || '')
}
</script>

<template>
    <div class="markdown-message">
        <div class="markdown-message-actions">
            <button
                type="button"
                class="markdown-copy-message"
                @click="copyMessage"
            >
                复制回答
            </button>
        </div>

        <div
            class="markdown-body"
            v-html="rendered.html"
            @click="handleRenderedClick"
        />
    </div>
</template>

<style scoped lang="scss">
.markdown-message {
    width: 100%;
    min-width: 0;
}

.markdown-message-actions {
    display: flex;
    justify-content: flex-end;
    margin-bottom: 6px;
}

.markdown-copy-message,
.markdown-copy-code {
    padding: 4px 10px;
    border: 1px solid #dcdfe6;
    border-radius: 5px;
    background: #fff;
    color: #606266;
    font-size: 12px;
    cursor: pointer;

    &:hover {
        border-color: #409eff;
        color: #409eff;
    }
}

.markdown-body {
    overflow-wrap: anywhere;
    color: #303133;
    font-size: 14px;
    line-height: 1.8;

    :deep(h1),
    :deep(h2),
    :deep(h3),
    :deep(h4) {
        margin: 18px 0 10px;
        font-weight: 600;
        line-height: 1.4;
    }

    :deep(h1) {
        font-size: 22px;
    }

    :deep(h2) {
        font-size: 19px;
    }

    :deep(h3) {
        font-size: 16px;
    }

    :deep(p) {
        margin: 8px 0;
    }

    :deep(ul),
    :deep(ol) {
        padding-left: 24px;
        margin: 8px 0;
    }

    :deep(li) {
        margin: 4px 0;
    }

    :deep(blockquote) {
        margin: 12px 0;
        padding: 8px 14px;
        border-left: 4px solid #409eff;
        background: #f5f7fa;
        color: #606266;
    }

    :deep(a) {
        color: #409eff;
        text-decoration: none;

        &:hover {
            text-decoration: underline;
        }
    }

    :deep(code:not(.hljs)) {
        padding: 2px 5px;
        border-radius: 4px;
        background: #eef1f5;
        color: #c7254e;
        font-family: Consolas, Monaco, monospace;
        font-size: 13px;
    }

    :deep(table) {
        display: block;
        width: 100%;
        overflow-x: auto;
        border-collapse: collapse;
        margin: 12px 0;
    }

    :deep(th),
    :deep(td) {
        padding: 8px 12px;
        border: 1px solid #dcdfe6;
        text-align: left;
    }

    :deep(th) {
        background: #f5f7fa;
        font-weight: 600;
    }

    :deep(hr) {
        margin: 16px 0;
        border: 0;
        border-top: 1px solid #ebeef5;
    }

    :deep(.markdown-code-block) {
        overflow: hidden;
        margin: 12px 0;
        border: 1px solid #30363d;
        border-radius: 8px;
        background: #0d1117;
    }

    :deep(.markdown-code-header) {
        display: flex;
        justify-content: space-between;
        align-items: center;
        padding: 8px 12px;
        border-bottom: 1px solid #30363d;
        background: #161b22;
        color: #c9d1d9;
        font-size: 12px;
    }

    :deep(.markdown-copy-code) {
        border-color: #484f58;
        background: #21262d;
        color: #c9d1d9;

        &:hover {
            border-color: #58a6ff;
            color: #58a6ff;
        }
    }

    :deep(.markdown-code-block pre) {
        overflow-x: auto;
        padding: 14px;
        margin: 0;
        background: transparent;
        line-height: 1.6;
    }

    :deep(.markdown-code-block pre code) {
        font-family: Consolas, Monaco, 'Courier New', monospace;
        font-size: 13px;
    }
}
</style>
