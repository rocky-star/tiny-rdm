import { computed, h, reactive, ref } from 'vue'
import { useI18n } from 'vue-i18n'
import { NIcon } from 'naive-ui'
import { isEmpty, truncate } from 'lodash'
import { decodeTypes, formatTypes } from '@/consts/value_view_type.js'
import { TextAlignType } from '@/consts/text_align_type.js'
import { nativeRedisKey } from '@/utils/key_convert.js'
import { ClipboardSetText } from 'wailsjs/runtime/runtime.js'
import EditableTableColumn from '@/components/common/EditableTableColumn.vue'
import Edit from '@/components/icons/Edit.vue'

export const collectionValueProps = {
    name: String,
    db: Number,
    keyPath: String,
    keyCode: {
        type: Array,
        default: null,
    },
    ttl: {
        type: Number,
        default: -1,
    },
    value: {
        type: [String, Array],
        default: () => [],
    },
    size: Number,
    length: Number,
    format: {
        type: String,
        default: formatTypes.RAW,
    },
    decode: {
        type: String,
        default: decodeTypes.NONE,
    },
    end: Boolean,
    loading: Boolean,
    textAlign: Number,
}

export const collectionValueEmits = ['loadmore', 'loadall', 'reload', 'match', 'update:textAlign']

export const DEFAULT_ELLIPSIS = {
    tooltip: {
        style: {
            maxWidth: '50vw',
            maxHeight: '50vh',
        },
        scrollable: true,
    },
    lineClamp: 1,
}

/**
 * Shared state, edit lifecycle, and Naive UI table column builders for collection value views
 * (Hash, Set, ZSet, List).
 */
export function useCollectionValue(props, emit, options = {}) {
    const i18n = useI18n()
    const tableViewRef = ref(null)
    const filterOption = ref(null)

    const keyName = computed(() => {
        return !isEmpty(props.keyCode) ? props.keyCode : props.keyPath
    })

    const isCode = computed(() => {
        return props.format === formatTypes.JSON || props.format === formatTypes.UNICODE_JSON
    })

    const textAlignValue = computed(() => {
        return props.textAlign !== TextAlignType.Left ? 'center' : 'left'
    })

    const currentEditRow = reactive({
        no: 0,
        key: '',
        score: 0,
        value: null,
        format: formatTypes.RAW,
        decode: decodeTypes.NONE,
        ...options.extraEditFields,
    })

    const inEdit = computed(() => {
        return currentEditRow.no > 0
    })

    const startEdit = ({ no, value, key = '', score = 0 }) => {
        currentEditRow.no = no
        currentEditRow.key = key
        currentEditRow.score = score
        currentEditRow.value = value
        currentEditRow.decode = props.decode
        currentEditRow.format = props.format
    }

    const resetEdit = () => {
        currentEditRow.no = 0
        currentEditRow.key = ''
        currentEditRow.score = 0
        currentEditRow.value = null
    }

    const createNoColumn = ({ getRowNo = (_, index) => index + 1 } = {}) => {
        return computed(() => ({
            key: 'no',
            title: '#',
            width: 80,
            align: 'center',
            titleAlign: 'center',
            render: (row, index) => {
                const rowNo = getRowNo(row, index)
                if (inEdit.value && rowNo === currentEditRow.no) {
                    return h(NIcon, { size: 16, color: 'red' }, () => h(Edit, { strokeWidth: 5 }))
                }
                return rowNo
            },
        }))
    }

    const createValueColumn = ({ resizable = false, filterable = true, strikethroughRemoved = false } = {}) => {
        return computed(() => {
            const col = {
                key: 'value',
                title: () => i18n.t('common.value'),
                align: isCode.value ? 'left' : textAlignValue.value,
                titleAlign: 'center',
                ellipsis: isCode.value ? false : DEFAULT_ELLIPSIS,
                className: inEdit.value ? 'clickable' : '',
                render: (row) => {
                    if (isCode.value) {
                        const val = row.dv || nativeRedisKey(row.v)
                        return h('pre', { class: 'pre-wrap' }, val)
                    }
                    let val = row.dv || nativeRedisKey(row.v, 500)
                    val = truncate(val, { length: 500 })
                    if (strikethroughRemoved && row.rm === true) {
                        return h('s', {}, val)
                    }
                    return val
                },
            }
            if (resizable) {
                col.resizable = true
            }
            if (filterable) {
                col.filterOptionValue = filterOption.value
                col.filter = (filterValue, row) => {
                    if (isEmpty(filterValue)) {
                        return true
                    }
                    const val = row.dv || nativeRedisKey(row.v)
                    return !!~val.indexOf(filterValue.toString())
                }
            }
            return col
        })
    }

    const createActionColumn = ({
        getBindKey,
        getCopyValue = (row) => row.v,
        canRefresh = false,
        onRefresh,
        onEdit,
        onDelete,
    }) => {
        return {
            key: 'action',
            title: () => i18n.t('interface.action'),
            width: 120,
            align: 'center',
            titleAlign: 'center',
            fixed: 'right',
            render: (row, index) => {
                const columnProps = {
                    editing: false,
                    bindKey: getBindKey(row, index),
                    onCopy: async () => {
                        await ClipboardSetText(getCopyValue(row, index))
                        $message.success(i18n.t('interface.copy_succ'))
                    },
                    onEdit: () => onEdit(row, index),
                    onDelete: () => onDelete(row, index),
                }
                if (canRefresh) {
                    columnProps.canRefresh = true
                    columnProps.onRefresh = () => onRefresh(row, index)
                }
                return h(EditableTableColumn, columnProps)
            },
        }
    }

    const onFilterChange = (val) => {
        filterOption.value = val
    }

    const reset = () => {
        resetEdit()
        tableViewRef.value?.reset()
    }

    return {
        i18n,
        tableViewRef,
        filterOption,
        keyName,
        isCode,
        textAlignValue,
        currentEditRow,
        inEdit,
        startEdit,
        resetEdit,
        createNoColumn,
        createValueColumn,
        createActionColumn,
        onFilterChange,
        reset,
    }
}
