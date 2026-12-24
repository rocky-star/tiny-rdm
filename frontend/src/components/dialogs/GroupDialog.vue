<script setup>
import { computed, reactive, ref, watch } from 'vue'
import useDialog from 'stores/dialog'
import { useI18n } from 'vue-i18n'
import useConnectionStore from 'stores/connections.js'
import { get, isEmpty } from 'lodash'
import {
    getGroupLeafName,
    isGroupOrDescendant,
    isValidGroupSegment,
    joinGroupPath,
} from '@/utils/group_path.js'

/**
 * Dialog for create or rename group (supports nested parent selection)
 */

const i18n = useI18n()
const editGroup = ref('')
const groupForm = reactive({
    parent: '',
    name: '',
})
const groupFormRef = ref(null)

const formRules = computed(() => {
    const requiredMsg = i18n.t('dialogue.field_required')
    return {
        name: [
            { required: true, message: requiredMsg, trigger: 'input' },
            {
                validator: (rule, value) => isValidGroupSegment(value),
                message: i18n.t('dialogue.illegal_characters'),
                trigger: 'input',
            },
        ],
    }
})

const isRenameMode = computed(() => !isEmpty(editGroup.value))

const dialogStore = useDialog()
const connectionStore = useConnectionStore()

const filterOutSubtree = (nodes, excludedPath) => {
    if (isEmpty(excludedPath)) {
        return nodes
    }
    const result = []
    for (const node of nodes || []) {
        if (isGroupOrDescendant(node.key, excludedPath)) {
            continue
        }
        const copy = { key: node.key, label: node.label }
        if (!isEmpty(node.children)) {
            const sub = filterOutSubtree(node.children, excludedPath)
            if (sub.length > 0) {
                copy.children = sub
            }
        }
        result.push(copy)
    }
    return result
}

const parentGroupOptions = computed(() => {
    const tree = isRenameMode.value
        ? filterOutSubtree(connectionStore.groupTree, editGroup.value)
        : connectionStore.groupTree
    return [
        {
            key: '',
            label: i18n.t('dialogue.group.root'),
        },
        ...tree,
    ]
})

watch(
    () => dialogStore.groupDialogVisible,
    (visible) => {
        if (visible) {
            editGroup.value = dialogStore.editGroup || ''
            groupForm.parent = dialogStore.parentGroup || ''
            groupForm.name = isRenameMode.value ? getGroupLeafName(editGroup.value) : ''
            groupFormRef.value?.restoreValidation()
        }
    },
)

const onConfirm = async () => {
    try {
        await groupFormRef.value?.validate((errs) => {
            const err = get(errs, '0.0.message')
            if (err != null) {
                $message.error(err)
            }
        })

        const fullPath = joinGroupPath(groupForm.parent, groupForm.name.trim())
        if (isRenameMode.value) {
            const { success, msg } = await connectionStore.renameGroup(editGroup.value, fullPath)
            if (success) {
                $message.success(i18n.t('dialogue.handle_succ'))
            } else {
                $message.error(msg)
                return false
            }
        } else {
            const { success, msg } = await connectionStore.createGroup(fullPath)
            if (success) {
                $message.success(i18n.t('dialogue.handle_succ'))
                if (dialogStore.newGroupCallback != null) {
                    dialogStore.newGroupCallback(fullPath)
                }
            } else {
                $message.error(msg)
                return false
            }
        }
    } catch (e) {
        const msg = get(e, 'message')
        if (!isEmpty(msg)) {
            $message.error(msg)
        }
        return false
    }
}

const onClose = () => {
    if (isRenameMode.value) {
        dialogStore.closeRenameGroupDialog()
    } else {
        dialogStore.closeNewGroupDialog()
    }
}
</script>

<template>
    <n-modal
        v-model:show="dialogStore.groupDialogVisible"
        :closable="false"
        :mask-closable="false"
        :negative-button-props="{ size: 'medium' }"
        :negative-text="$t('common.cancel')"
        :positive-button-props="{ size: 'medium' }"
        :positive-text="$t('common.confirm')"
        :show-icon="false"
        :title="isRenameMode ? $t('dialogue.group.rename') : $t('dialogue.group.new')"
        close-on-esc
        preset="dialog"
        transform-origin="center"
        @esc="onClose"
        @positive-click="onConfirm"
        @negative-click="onClose">
        <n-form
            ref="groupFormRef"
            :model="groupForm"
            :rules="formRules"
            :show-require-mark="false"
            label-placement="top">
            <n-form-item :label="$t('dialogue.group.parent')" path="parent">
                <n-tree-select
                    v-model:value="groupForm.parent"
                    :options="parentGroupOptions"
                    default-expand-all
                    filterable
                    key-field="key"
                    label-field="label" />
            </n-form-item>
            <n-form-item :label="$t('dialogue.group.name')" path="name" required>
                <n-input v-model:value="groupForm.name" placeholder="" />
            </n-form-item>
        </n-form>
    </n-modal>
</template>

<style lang="scss" scoped></style>
