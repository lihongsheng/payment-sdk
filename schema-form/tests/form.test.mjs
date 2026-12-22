import { test } from 'node:test'
import assert from 'node:assert/strict'
import { compile, defaults, keys, pointer, update } from '../dist/core.js'
import React from 'react'
import { renderToStaticMarkup } from 'react-dom/server'
import SchemaForm from '../dist/SchemaForm.js'
import { createServer } from 'vite'
import vue from '@vitejs/plugin-vue'
import { createSSRApp } from 'vue'
import { renderToString } from 'vue/server-renderer'
import ElementPlus from 'element-plus'

const schema = {
  type:'object', 'x-order':['count','flag'], required:['flag','count','items'],
  properties:{
    flag:{type:'boolean',default:true}, count:{type:'integer',default:42},
    items:{type:'array',items:{type:'object',required:['key'],properties:{
      key:{type:'string',title:'令牌',writeOnly:true,minLength:2}
    }}}
  }
}
const value={flag:false,count:0,items:[{key:'abc'}]}
test('field order, defaults, immutable updates and nested validation',()=>{
  assert.deepEqual(keys(schema),['count','flag','items'])
  assert.deepEqual(defaults(schema,value),value)
  const validate=compile(schema)
  assert.equal(Object.keys(validate(value)).length,0)
  const next=update(value,['items',0,'key'],'')
  assert.equal(value.items[0].key,'abc')
  assert.ok(validate(next)['/items/0/key'])
  assert.equal(pointer(['a/b','~']),'/a~1b/~0')
})
test('React renders nested credentials and field errors',()=>{
  const html=renderToStaticMarkup(React.createElement(SchemaForm,{schema,value,errors:{'/items/0/key':'invalid'}}))
  assert.match(html,/type="password"/)
  assert.match(html,/invalid/)
  assert.match(html,/令牌/)
})
test('Vue renders the same nested credentials and field errors',async()=>{
  const server=await createServer({configFile:false,plugins:[vue()],server:{middlewareMode:true,hmr:false},optimizeDeps:{noDiscovery:true}})
  try {
    const {default:Form}=await server.ssrLoadModule('/examples/SchemaForm.vue')
    const html=await renderToString(createSSRApp(Form,{schema,modelValue:value,errors:{'/items/0/key':'invalid'}}).use(ElementPlus))
    assert.match(html,/type="password"/)
    assert.match(html,/invalid/)
    assert.match(html,/令牌/)
  } finally { await server.close() }
})
