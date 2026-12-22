# Schema Form

本目录随 payment-sdk 一起维护。Go 包可直接引用，无需初始化支付渠道。Vue 3 和 React 示例共享 [TypeScript 核心](examples/core.ts)。package.json 仅用于本地测试，不发布 npm 包。宿主应用负责请求、保存、鉴权和主题。

## Go 生成和校验

```go
import form "github.com/lihongsheng/payment-sdk/schema-form"

func tokenForm() (*form.Schema, *form.Validator, error) {
    doc := form.Object("接口配置").
        Field("token", form.String("访问令牌").Control(form.UISchema{
            InputType: form.InputPassword,
        }), true).
        Field("enabled", (&form.Schema{Type: form.SchemaBoolean, Title: "启用"}).WithDefault(true), false).
        Document("urn:example:connection:v1")
    validator, err := form.Compile(doc)
    return doc, validator, err
}
```

将 doc 作为 JSON 返回给前端。服务端复用编译结果，调用 `validator.ValidateJSON(raw)` 校验输入。支付渠道可直接使用 SDK 的 `ChannelOptions()` 和 `ValidateConfig()`。原有 `config/params` 类型和常量保留别名。

## 前端构建

在 payment-sdk/schema-form 中执行以下命令。联测需要本机安装 Go 和 Node.js 20 以上版本。

```sh
npm ci
npm test
```

复制 examples/core.ts 及需要的框架源码到宿主项目同一目录，并安装 ajv 8 和 ajv-formats 3。Vue 使用 SchemaForm.vue、SchemaField.vue，React 使用 SchemaForm.tsx。Vue 示例使用 Vue 3.5、Element Plus 2.8 以上版本，需全局注册 Element Plus 并支持 Vue 单文件组件。React 示例依赖 React 18 以上版本，可直接在 Tailwind 工程使用。

## Vue

[Vue 实现](examples/SchemaForm.vue) 支持 v-model、disabled、errors，并通过组件 ref 暴露 validate()。以下示例由宿主传入 schema 和初始值。

```vue
<script setup>
import { ref } from 'vue'
import SchemaForm from './SchemaForm.vue'

const props = defineProps(['schema', 'initial'])
const emit = defineEmits(['save'])
const form = ref()
const value = ref(props.initial ?? {})
const errors = ref({})
function save() {
  errors.value = form.value.validate()
  if (!Object.keys(errors.value).length) emit('save', value.value)
}
</script>
<template>
  <SchemaForm ref="form" :schema="schema" v-model="value" :errors="errors" />
  <button type="button" @click="save">保存</button>
</template>
```

## React

[React 实现](examples/SchemaForm.tsx) 使用受控输入。切换渠道或账号时用不同的 key 重新挂载编辑器，避免沿用其他账号的凭据。

```tsx
import { useMemo, useState } from 'react'
import { compile, defaults, type Model, type Schema, type Errors } from './core'
import SchemaForm from './SchemaForm'

export function Editor({schema, initial, save}: {
  schema: Schema; initial: Model; save: (data: Model) => void
}) {
  const [value, setValue] = useState(() => defaults(schema, initial) as Model)
  const [errors, setErrors] = useState<Errors>({})
  const validate = useMemo(() => compile(schema), [schema])
  return <>
    <SchemaForm schema={schema} value={value} onChange={setValue} errors={errors} />
    <button type="button" onClick={() => {
      const next = validate(value)
      setErrors(next)
      if (!Object.keys(next).length) save(value)
    }}>保存</button>
  </>
}
```

## 约定

- 仅加载受信任的 Schema。字段按 `x-order` 排序，未列出的属性追加在末尾。`x-ui` 可配置 input_type、placeholder、rows 和 validate_type。
- 对象和数组递归渲染。枚举使用 enum 或 oneOf 的 const/title。错误按 JSON Pointer 定位，例如 `/items/0/token`。
- JSON Schema 2020-12 负责结构校验。前端额外检查手机号、域名和 PEM 外观，实际密钥解析仍由服务端驱动完成。
- defaults 保留 false、0 和已有配置，省略空的可选输入。writeOnly 在文档生成时清除默认值和示例。此标记不提供加密能力，业务方需限制凭据读取，禁止将完整配置写入日志。
