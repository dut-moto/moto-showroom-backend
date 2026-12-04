'use strict'

const app = {
  token: sessionStorage.getItem('moto_admin_session') || '',
  account: null,
  section: 'bikes',
  change: 0
}
const byId = id => document.getElementById(id)
const content = byId('content')
const feedback = message => { byId('feedback').textContent = message }

function element(tag, text = '') {
  const node = document.createElement(tag)
  node.textContent = text
  return node
}

function button(label, action, primary = false) {
  const node = element('button', label)
  node.type = 'button'
  if (primary) node.className = 'primary'
  node.onclick = () => perform(node, action)
  return node
}

async function perform(node, action) {
  node.disabled = true
  feedback('')
  try {
    await action()
  } catch (error) {
    feedback(error.message)
  } finally {
    node.disabled = false
  }
}

async function api(path, { method = 'GET', body, file = false } = {}) {
  const headers = {}
  if (app.token) headers.Authorization = 'Bearer ' + app.token
  if (body !== undefined && !(body instanceof FormData)) {
    headers['Content-Type'] = 'application/json'
    body = JSON.stringify(body)
  }
  const response = await fetch('/api/v1/admin' + path, { method, headers, body })
  if (response.ok && file) return response.blob()
  const payload = await response.json()
  if (!response.ok || payload.code !== 0) {
    if (response.status === 401 && path !== '/auth/login') displayLogin()
    throw new Error(payload.message || '请求失败')
  }
  return payload.data
}

const statuses = ['draft', 'published', 'offline']
const accountStates = ['active', 'disabled']
const text = (key, label, extra = {}) => ({ key, label, type: 'text', ...extra })
const numeric = (key, label, extra = {}) => ({ key, label, type: 'number', ...extra })
const choice = (key, label, values) => ({ key, label, type: 'select', values })
const image = (key, label) => text(key, label, { image: true, maxLength: 500 })
const contentFields = [
  text('title', '标题', { maxLength: 120 }), image('image', '图片'),
  numeric('bikeId', '关联车型 ID', { optional: true, min: 1 }),
  choice('status', '发布状态', statuses), numeric('sort', '排序', { value: 0 })
]
const sections = {
  bikes: { label: '车型', columns: { id: 'ID', name: '车型', series: '车系', price: '价格（元）', status: '状态' }, fields: [
    text('name', '车型名称', { maxLength: 120 }), text('series', '车系', { maxLength: 80 }),
    numeric('price', '价格（元）', { step: 0.01, max: 999999999.99 }), image('cover', '封面'), choice('status', '发布状态', statuses),
    numeric('sort', '排序', { value: 0 }), text('params', '车型参数（JSON）', { type: 'textarea', json: true, value: { '排量': '300 cc' } }),
    text('images', '图集（JSON）', { type: 'textarea', json: true, value: [], gallery: true })
  ] },
  banners: { label: '首页 Banner', columns: { id: 'ID', title: '标题', bikeId: '关联车型', status: '状态', sort: '排序' }, fields: contentFields },
  news: { label: '新车资讯', columns: { id: 'ID', title: '标题', summary: '摘要', status: '状态', sort: '排序' },
    fields: [...contentFields, text('summary', '摘要', { type: 'textarea', maxLength: 500 })] },
  activities: { label: '活动', columns: { id: 'ID', title: '活动', location: '地点', status: '状态', signupCount: '报名人数' }, fields: [
    text('title', '活动标题', { maxLength: 120 }), image('cover', '封面'), text('location', '地点', { maxLength: 200 }),
    text('description', '活动详情', { type: 'textarea', maxLength: 8000 }),
    text('startAt', '开始时间', { type: 'datetime-local' }), text('endAt', '结束时间', { type: 'datetime-local' }),
    numeric('quota', '名额', { min: 1 }), choice('status', '发布状态', statuses)
  ] },
  users: { label: '小程序用户', privileged: true, columns: { id: 'ID', username: '用户名', nickname: '昵称', phoneMasked: '联系号码', status: '状态' } },
  accounts: { label: '后台账号', privileged: true, columns: { id: 'ID', username: '账号', role: '角色', status: '状态' }, fields: [
    text('username', '用户名', { maxLength: 80 }),
    text('password', '密码（新建必填，编辑可留空）', { type: 'password', optional: true }),
    choice('role', '角色', ['operator', 'admin']), choice('status', '账号状态', accountStates)
  ] },
  analytics: { label: '数据分析' }
}

const stateLabel = { draft: '草稿', published: '已发布', offline: '已下架', active: '正常', disabled: '已禁用', admin: '管理员', operator: '运营', confirmed: '已报名' }
const yuanFormat = new Intl.NumberFormat('zh-CN', { minimumFractionDigits: 2, maximumFractionDigits: 2 })
function formatValue(key, value) {
  if (value == null || value === '') return '—'
  if (key === 'status' || key === 'role') return stateLabel[value] || value
  if (key === 'createdAt') return new Date(value).toLocaleString('zh-CN')
  if (key === 'price') return yuanFormat.format(value / 100)
  return value
}

function displayLogin() {
  app.change++
  app.token = ''
  app.account = null
  sessionStorage.removeItem('moto_admin_session')
  byId('workspace').hidden = true
  byId('logout').hidden = true
  byId('login-panel').hidden = false
}

async function displayWorkspace() {
  app.account = await api('/me')
  byId('login-panel').hidden = true
  byId('logout').hidden = false
  byId('workspace').hidden = false
  const navigation = byId('navigation')
  navigation.replaceChildren()
  for (const [key, section] of Object.entries(sections)) {
    if (section.privileged && app.account.role !== 'admin') continue
    const node = button(section.label, () => openSection(key))
    node.dataset.section = key
    navigation.append(node)
  }
  await openSection('bikes')
}

async function openSection(key) {
  const change = ++app.change
  app.section = key
  for (const node of byId('navigation').children) {
    if (node.dataset.section === key) node.setAttribute('aria-current', 'page')
    else node.removeAttribute('aria-current')
  }
  byId('heading').textContent = sections[key].label
  content.replaceChildren(element('p', '加载中…'))
  if (key === 'analytics') {
    await analytics(change)
    return
  }
  await list('/' + key, sections[key], 1, '', change)
}

async function list(path, section, page, keyword, change) {
  const query = new URLSearchParams({ page, keyword })
  const result = await api(path + '?' + query)
  if (change !== app.change) return
  const toolbar = element('form')
  toolbar.className = 'toolbar'
  const search = element('input')
  search.type = 'search'
  search.maxLength = 100
  search.placeholder = '关键词'
  search.setAttribute('aria-label', '搜索关键词')
  search.value = keyword
  const submit = element('button', '搜索')
  toolbar.append(search, submit)
  toolbar.onsubmit = event => {
    event.preventDefault()
    const requested = ++app.change
    perform(submit, () => list(path, section, 1, search.value, requested))
  }
  if (section.back) toolbar.prepend(button('返回活动', () => openSection('activities')))
  if (section.fields) toolbar.append(button('新增', () => editor(path, section, null, ++app.change), true))
  if (section.export && app.account.role === 'admin') {
    toolbar.append(button('导出 CSV', async () => {
      const file = await api(path + '/export', { file: true })
      const url = URL.createObjectURL(file)
      const link = element('a')
      link.href = url
      link.download = 'signups.csv'
      link.click()
      setTimeout(() => URL.revokeObjectURL(url), 1000)
    }))
  }
  const wrap = element('div')
  wrap.className = 'table-wrap'
  if (!result.list.length) {
    wrap.append(element('p', '暂无数据'))
  } else {
    const table = element('table')
    const header = table.createTHead().insertRow()
    for (const label of Object.values(section.columns)) header.append(element('th', label))
    header.append(element('th', '操作'))
    const rows = table.createTBody()
    for (const item of result.list) {
      const row = rows.insertRow()
      for (const key of Object.keys(section.columns)) row.insertCell().textContent = formatValue(key, item[key])
      const actions = row.insertCell()
      actions.className = 'actions'
      if (section.fields) actions.append(button('编辑', () => editor(path, section, item.id, ++app.change)))
      if (path === '/bikes') actions.append(button('删除', async () => {
        if (confirm('确定删除此车型？')) {
          await api(path + '/' + item.id, { method: 'DELETE' })
          await openSection(app.section)
        }
      }))
      if (path === '/users') actions.append(button(item.status === 'active' ? '禁用' : '启用', async () => {
        const status = item.status === 'active' ? 'disabled' : 'active'
        if (confirm('确定更改此用户的状态？')) {
          await api(path + '/' + item.id + '/status', { method: 'PUT', body: { status } })
          await openSection(app.section)
        }
      }))
      if (path === '/activities') actions.append(button('报名名单', () => signups(item)))
      if (section.showDetails) {
        const details = element('button', '查看详情')
        details.type = 'button'
        details.onclick = () => section.showDetails(item)
        actions.append(details)
      }
    }
    wrap.append(table)
  }
  const pagination = element('div')
  pagination.className = 'toolbar'
  const prev = button('上一页', () => list(path, section, page - 1, keyword, ++app.change))
  const next = button('下一页', () => list(path, section, page + 1, keyword, ++app.change))
  prev.disabled = page <= 1
  next.disabled = page * result.pageSize >= result.total
  pagination.append(prev, element('span', '第 ' + page + ' 页 · 共 ' + result.total + ' 条'), next)
  content.replaceChildren(toolbar, wrap, pagination)
}

async function signups(item) {
  byId('heading').textContent = item.title + ' · 报名名单'
  await list('/activities/' + item.id + '/signups', {
    back: true, export: true, showDetails: signupDetails,
    columns: { signupId: '报名编号', nickname: '昵称', phoneMasked: '联系号码', createdAt: '报名时间', status: '状态' }
  }, 1, '', ++app.change)
}

function signupDetails(record) {
  const dialog = element('dialog')
  const title = element('h2', '报名详情')
  title.id = 'signup-detail-title'
  dialog.setAttribute('aria-labelledby', title.id)
  const fields = element('dl')
  for (const [key, label] of Object.entries({
    title: '活动', signupId: '报名编号', username: '用户名', nickname: '昵称',
    phoneMasked: '联系号码', createdAt: '报名时间', status: '报名状态'
  })) {
    fields.append(element('dt', label), element('dd', formatValue(key, record[key])))
  }
  dialog.append(title, fields, button('关闭', () => dialog.close()))
  dialog.addEventListener('close', () => dialog.remove(), { once: true })
  content.append(dialog)
  dialog.showModal()
}

async function editor(path, section, id, change) {
  const item = id ? await api(path + '/' + id) : {}
  if (change !== app.change) return
  byId('heading').textContent = (id ? '编辑' : '新增') + section.label
  const form = element('form')
  const controls = new Map()
  for (const field of section.fields) {
    const label = element('label', field.label)
    const input = element(field.type === 'select' || field.type === 'textarea' ? field.type : 'input')
    if (field.type === 'select') {
      for (const value of field.values) {
        const option = element('option', stateLabel[value])
        option.value = value
        input.append(option)
      }
    } else if (field.type !== 'textarea') input.type = field.type
    if (field.maxLength) input.maxLength = field.maxLength
    if (field.type === 'number') {
      input.min = field.min ?? 0
      if (field.step != null) input.step = field.step
      if (field.max != null) input.max = field.max
    }
    const value = item[field.key] ?? field.value
    if (value != null) {
      if (field.json) input.value = JSON.stringify(value, null, 2)
      else if (field.key === 'price') input.value = (value / 100).toFixed(2)
      else if (field.type === 'datetime-local') {
        const date = new Date(value)
        input.value = new Date(date.getTime() - date.getTimezoneOffset() * 60000).toISOString().slice(0, 16)
      } else input.value = value
    }
    input.required = !field.optional || (!id && field.key === 'password')
    label.append(input)
    form.append(label)
    if (field.image || field.gallery) {
      const upload = element('input')
      upload.type = 'file'
      upload.accept = 'image/png,image/jpeg'
      upload.setAttribute('aria-label', '上传' + field.label)
      form.append(upload, button('上传' + (field.gallery ? '图集照片' : '图片'), async () => {
        if (!upload.files.length) throw new Error('请先选择图片')
        const payload = new FormData()
        payload.append('file', upload.files[0])
        const reply = await api('/media/images', { method: 'POST', body: payload })
        if (field.gallery) {
          const images = JSON.parse(input.value)
          if (!Array.isArray(images)) throw new Error('图集内容必须是数组')
          images.push({ url: reply.url, type: 'detail', sort: images.length })
          input.value = JSON.stringify(images, null, 2)
        } else input.value = reply.url
      }))
    }
    controls.set(field, input)
  }
  const submit = element('button', '保存')
  submit.className = 'primary'
  form.append(submit, button('取消', () => openSection(app.section)))
  form.onsubmit = event => {
    event.preventDefault()
    perform(submit, async () => {
      const body = {}
      for (const [field, input] of controls) {
        const value = input.value
        if (field.optional && !value) continue
        try {
          if (field.json) body[field.key] = JSON.parse(value)
          else if (field.key === 'price') body[field.key] = Math.round(Number(value) * 100)
          else if (field.type === 'number') body[field.key] = Number(value)
          else if (field.type === 'datetime-local') body[field.key] = new Date(value).toISOString()
          else body[field.key] = value
        } catch {
          throw new Error(field.label + '格式无效')
        }
      }
      if (!confirm('确定保存当前修改？')) return
      await api(id ? path + '/' + id : path, { method: id ? 'PUT' : 'POST', body })
      await openSection(app.section)
      feedback('已保存')
    })
  }
  content.replaceChildren(form)
}

async function analytics(change) {
  const toolbar = element('form')
  toolbar.className = 'toolbar analytics-filters'
  const from = element('input')
  const to = element('input')
  from.type = to.type = 'date'
  const fromLabel = element('label', '起始日期')
  const toLabel = element('label', '结束日期')
  fromLabel.append(from)
  toLabel.append(to)
  const insight = element('section')
  insight.className = 'analytics-insight'
  insight.hidden = true
  const notes = element('p')
  insight.append(element('h2', 'AI 解读'), notes)
  const charts = element('div')
  let appliedQuery
  async function refresh() {
    const dates = new URLSearchParams()
    if (from.value) dates.set('from', from.value)
    if (to.value) dates.set('to', to.value)
    const report = await api('/analytics/overview?' + dates)
    const start = report.trend[0].date
    const end = report.trend.at(-1).date
    if (!appliedQuery) {
      from.value = start
      to.value = end
    }
    appliedQuery = '?' + new URLSearchParams({ from: start, to: end })
    charts.replaceChildren(element('p', '统计区间 ' + start + ' 至 ' + end + ' · 数据来源 模拟会话'))
    renderChart(charts, '访问趋势（PV）', report.trend, item => item.date)
    renderChart(charts, '模块热度与平均停留', report.modules, item => item.name)
    renderChart(charts, '活动报名转化漏斗', report.funnel, item => item.name, true)
    insight.hidden = true
    notes.textContent = ''
  }
  const apply = element('button', '应用筛选')
  apply.className = 'primary'
  toolbar.onsubmit = event => {
    event.preventDefault()
    return perform(apply, refresh)
  }
  toolbar.append(fromLabel, toLabel, apply, button('生成 AI 解读', async () => {
    const requested = appliedQuery
    const result = await api('/analytics/insights' + requested, { method: 'POST' })
    if (requested === appliedQuery) {
      notes.textContent = result.text
      insight.hidden = false
    }
  }))
  await refresh()
  if (change === app.change) content.replaceChildren(toolbar, insight, charts)
}

function renderChart(host, title, rows, label, conversion = false) {
  host.append(element('h2', title))
  const max = Math.max(1, ...rows.map(row => row.count))
  for (const [index, row] of rows.entries()) {
    const line = element('div')
    line.className = 'chart-row'
    const progress = element('progress')
    progress.max = max
    progress.value = row.count
    progress.setAttribute('aria-label', label(row))
    let value = String(row.count || 0)
    if (row.avgSeconds) value += ' · ' + row.avgSeconds + ' 秒'
    if (conversion && index > 0 && rows[index - 1].count) {
      value += ' · ' + Math.round(100 * row.count / rows[index - 1].count) + '%'
    }
    line.append(element('span', label(row)), progress, element('span', value))
    host.append(line)
  }
}

byId('login').onsubmit = event => {
  event.preventDefault()
  const form = event.currentTarget
  perform(form.querySelector('button'), async () => {
    const credentials = Object.fromEntries(new FormData(form))
    const session = await api('/auth/login', { method: 'POST', body: credentials })
    app.token = session.token
    sessionStorage.setItem('moto_admin_session', app.token)
    form.reset()
    await displayWorkspace()
  })
}

byId('logout').onclick = event => perform(event.currentTarget, async () => {
  await api('/auth/logout', { method: 'POST' })
  displayLogin()
})

if (app.token) displayWorkspace().catch(error => feedback(error.message))
