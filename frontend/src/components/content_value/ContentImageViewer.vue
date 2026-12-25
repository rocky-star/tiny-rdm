<script setup>
import { computed, ref, watch } from 'vue'
import { useI18n } from 'vue-i18n'
import { useThemeVars } from 'naive-ui'
import { formatBytes } from '@/utils/byte_convert.js'

const MIME_LABEL_KEY = {
    'image/jpeg': 'interface.image_mime.jpeg',
    'image/jpg': 'interface.image_mime.jpeg',
    'image/png': 'interface.image_mime.png',
    'image/gif': 'interface.image_mime.gif',
    'image/webp': 'interface.image_mime.webp',
    'image/bmp': 'interface.image_mime.bmp',
    'image/x-ms-bmp': 'interface.image_mime.bmp',
    'image/x-icon': 'interface.image_mime.ico',
    'image/vnd.microsoft.icon': 'interface.image_mime.ico',
    'image/avif': 'interface.image_mime.avif',
    'image/jxl': 'interface.image_mime.jxl',
    'image/svg+xml': 'interface.image_mime.svg',
}

const props = defineProps({
    src: {
        type: String,
        default: '',
    },
    mime: {
        type: String,
        default: '',
    },
    size: {
        type: Number,
        default: 0,
    },
    compact: {
        type: Boolean,
        default: false,
    },
    border: {
        type: Boolean,
        default: false,
    },
})

const i18n = useI18n()
const themeVars = useThemeVars()
const naturalWidth = ref(0)
const naturalHeight = ref(0)
const loadError = ref(false)

watch(
    () => props.src,
    () => {
        naturalWidth.value = 0
        naturalHeight.value = 0
        loadError.value = false
    },
)

const onImageLoad = (e) => {
    const img = e?.target
    if (img) {
        naturalWidth.value = img.naturalWidth || 0
        naturalHeight.value = img.naturalHeight || 0
    }
    loadError.value = false
}

const onImageError = () => {
    loadError.value = true
}

const imgProps = computed(() => ({
    class: props.compact ? 'thumb-img is-compact' : 'thumb-img',
    onLoad: onImageLoad,
    onError: onImageError,
}))

const sizeText = computed(() => {
    if (props.size > 0) {
        return formatBytes(props.size)
    }
    return ''
})

const mimeLabel = computed(() => {
    const normalized = (props.mime || '').trim().toLowerCase()
    const key = MIME_LABEL_KEY[normalized]
    return key ? i18n.t(key) : props.mime
})

const dimensionText = computed(() => {
    if (naturalWidth.value > 0 && naturalHeight.value > 0) {
        return `${naturalWidth.value} × ${naturalHeight.value}`
    }
    return ''
})
</script>

<template>
    <div :class="['image-viewer', { 'is-compact': compact, 'has-border': border }]">
        <div v-if="loadError" class="image-error">
            <n-alert :show-icon="true" type="error">
                {{ $t('interface.image_load_failed') }}
            </n-alert>
        </div>
        <template v-else-if="src">
            <div class="thumb-frame">
                <n-image :img-props="imgProps" :src="src" object-fit="contain" show-toolbar-tooltip />
            </div>
            <div class="image-meta">
                <n-space :size="12" align="center" justify="center">
                    <n-tooltip v-if="mime" trigger="hover">
                        <template #trigger>
                            <n-tag :bordered="false" size="small" type="info">{{ mimeLabel }}</n-tag>
                        </template>
                        {{ mime }}
                    </n-tooltip>
                    <n-text v-if="dimensionText" depth="2" class="meta-item">
                        {{ dimensionText }}
                    </n-text>
                    <n-text v-if="sizeText" depth="2" class="meta-item">
                        {{ sizeText }}
                    </n-text>
                </n-space>
                <n-text depth="3" class="zoom-tip">{{ $t('interface.image_click_zoom') }}</n-text>
            </div>
        </template>
    </div>
</template>

<style lang="scss" scoped>
.image-viewer {
    display: flex;
    flex-direction: column;
    align-items: center;
    justify-content: center;
    gap: 12px;
    padding: 16px;
    height: 100%;
    width: 100%;
    box-sizing: border-box;
    overflow: auto;

    &.is-compact {
        padding: 8px;
        gap: 8px;
        height: auto;
    }

    &.has-border {
        border: 1px solid v-bind('themeVars.borderColor');
        border-radius: 3px;
    }
}

.thumb-frame {
    display: inline-flex;
    align-items: center;
    justify-content: center;
    padding: 8px;
    border-radius: 6px;
    border: 1px solid v-bind('themeVars.borderColor');
    background-image: linear-gradient(45deg, rgba(128, 128, 128, 0.12) 25%, transparent 25%),
        linear-gradient(-45deg, rgba(128, 128, 128, 0.12) 25%, transparent 25%),
        linear-gradient(45deg, transparent 75%, rgba(128, 128, 128, 0.12) 75%),
        linear-gradient(-45deg, transparent 75%, rgba(128, 128, 128, 0.12) 75%);
    background-size: 16px 16px;
    background-position:
        0 0,
        0 8px,
        8px -8px,
        -8px 0;
    box-shadow: 0 2px 8px rgba(0, 0, 0, 0.08);
    transition: box-shadow 0.2s ease;

    &:hover {
        box-shadow: 0 4px 14px rgba(0, 0, 0, 0.16);
    }

    :deep(.thumb-img) {
        display: block;
        max-width: 360px;
        max-height: 280px;
        border-radius: 3px;
        cursor: zoom-in;
    }

    :deep(.thumb-img.is-compact) {
        max-width: 220px;
        max-height: 150px;
    }
}

.image-meta {
    display: flex;
    flex-direction: column;
    align-items: center;
    gap: 4px;
    font-size: 12px;
}

.meta-item {
    font-size: 12px;
}

.zoom-tip {
    font-size: 11px;
}

.image-error {
    max-width: 360px;
}
</style>
