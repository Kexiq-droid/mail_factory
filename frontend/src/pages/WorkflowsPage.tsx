import * as React from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import {
  addEdge,
  Background,
  Controls,
  Handle,
  MarkerType,
  MiniMap,
  Position,
  ReactFlow,
  useEdgesState,
  useNodesState,
  type Connection,
  type Edge,
  type Node,
  type NodeProps,
} from '@xyflow/react'
import '@xyflow/react/dist/style.css'
import {
  Bell,
  CheckCircle2,
  Clock3,
  GitBranch,
  Mail,
  MessageSquareReply,
  Play,
  Plus,
  Save,
  Sparkles,
  Tag,
  Trash2,
  UserCheck,
  Workflow as WorkflowIcon,
} from 'lucide-react'
import { toast } from 'sonner'
import { del, get, post, put } from '@/lib/api'
import type { AIPrompt, Template, Workflow, WorkflowEdge, WorkflowNode } from '@/lib/types'
import { cn } from '@/lib/cn'
import { formatDateTime } from '@/lib/format'
import { useApp } from '@/app/AppProvider'
import {
  Badge,
  Button,
  Card,
  Checkbox,
  EmptyState,
  Field,
  Input,
  NativeSelect,
  PageHeader,
  Skeleton,
  Textarea,
} from '@/components/ui'

type FlowNodeData = {
  label: string
  nodeType: string
  configJson: string
}

type FlowNode = Node<FlowNodeData>

const nodeMeta: Record<string, { label: string; icon: React.ComponentType<{ className?: string }>; color: string; config: string }> = {
  start: { label: 'Начало', icon: Play, color: 'text-success', config: '{}' },
  send_email: { label: 'Отправить письмо', icon: Mail, color: 'text-accent', config: '{"template_id":0,"ab_template_id":0,"ab_split":50}' },
  ai_generate: { label: 'ИИ-черновик', icon: Sparkles, color: 'text-info', config: '{}' },
  wait: { label: 'Ожидание', icon: Clock3, color: 'text-warning', config: '{"days":3}' },
  check_reply: { label: 'Проверка ответа', icon: MessageSquareReply, color: 'text-info', config: '{}' },
  condition: { label: 'Условие', icon: GitBranch, color: 'text-info', config: '{"field":"status","operator":"equals","value":"interested"}' },
  change_status: { label: 'Сменить статус', icon: CheckCircle2, color: 'text-success', config: '{"status_slug":"interested"}' },
  add_tag: { label: 'Добавить тег', icon: Tag, color: 'text-muted', config: '{"tag":"follow-up"}' },
  notify: { label: 'Уведомление', icon: Bell, color: 'text-warning', config: '{"title":"Событие сценария","body":""}' },
  manual_approval: { label: 'Ручное согласование', icon: UserCheck, color: 'text-warning', config: '{}' },
  end: { label: 'Завершение', icon: WorkflowIcon, color: 'text-faint', config: '{}' },
}

function FlowNodeCard({ data, selected }: NodeProps<FlowNode>) {
  const meta = nodeMeta[data.nodeType] ?? nodeMeta.start!
  const Icon = meta.icon
  let summary = ''
  try {
    const config = JSON.parse(data.configJson) as Record<string, unknown>
    if (data.nodeType === 'wait') summary = `${config.days ?? 0} дн.`
    if (data.nodeType === 'send_email') summary = config.ab_template_id ? `A/B #${config.template_id} / #${config.ab_template_id}` : config.template_id ? `шаблон #${config.template_id}` : 'шаблон не выбран'
    if (data.nodeType === 'condition') summary = `${config.field ?? ''} ${config.operator ?? ''} ${config.value ?? ''}`
    if (data.nodeType === 'add_tag') summary = String(config.tag ?? '')
    if (data.nodeType === 'change_status') summary = String(config.status_slug ?? '')
  } catch {
    summary = 'некорректный JSON'
  }
  return (
    <div className={cn('w-[190px] rounded-lg border bg-surface px-3 py-2 shadow-card', selected ? 'border-accent' : 'border-line')}>
      {data.nodeType !== 'start' ? <Handle type="target" position={Position.Left} className="!h-2 !w-2 !border-surface !bg-faint" /> : null}
      <div className="flex items-center gap-2">
        <span className={cn('grid h-6 w-6 place-items-center rounded-md border border-line bg-elevated', meta.color)}><Icon className="h-3 w-3" /></span>
        <div className="min-w-0">
          <div className="truncate text-[11px] font-semibold">{data.label}</div>
          <div className="truncate text-[9px] text-faint">{summary || data.nodeType}</div>
        </div>
      </div>
      {data.nodeType !== 'end' ? <Handle type="source" position={Position.Right} className="!h-2 !w-2 !border-surface !bg-accent" /> : null}
    </div>
  )
}

const nodeTypes = { workflow: FlowNodeCard }

export function WorkflowsPage() {
  const { timezone } = useApp()
  const queryClient = useQueryClient()
  const [selectedID, setSelectedID] = React.useState<number | null>(null)
  const [nodes, setNodes, onNodesChange] = useNodesState<FlowNode>([])
  const [edges, setEdges, onEdgesChange] = useEdgesState<Edge>([])
  const [selectedNode, setSelectedNode] = React.useState<FlowNode | null>(null)
  const [name, setName] = React.useState('')
  const [description, setDescription] = React.useState('')
  const [status, setStatus] = React.useState('draft')
  const [dirty, setDirty] = React.useState(false)

  const list = useQuery({ queryKey: ['workflows'], queryFn: () => get<Workflow[]>('/api/workflows') })
  const templates = useQuery({ queryKey: ['templates'], queryFn: () => get<Template[]>('/api/templates') })
  const prompts = useQuery({ queryKey: ['ai-prompts'], queryFn: () => get<AIPrompt[]>('/api/ai/prompts') })
  const detail = useQuery({
    queryKey: ['workflow', selectedID],
    queryFn: () => get<Workflow>(`/api/workflows/${selectedID}`),
    enabled: Boolean(selectedID),
  })

  React.useEffect(() => {
    const first = list.data?.[0]
    if (first && !selectedID) setSelectedID(first.id)
  }, [list.data, selectedID])

  React.useEffect(() => {
    const workflow = detail.data
    if (!workflow) return
    setName(workflow.name)
    setDescription(workflow.description)
    setStatus(workflow.status)
    setNodes(workflow.nodes.map(toFlowNode))
    setEdges(workflow.edges.map(toFlowEdge))
    setDirty(false)
    setSelectedNode(null)
  }, [detail.data, setNodes, setEdges])

  const save = useMutation({
    mutationFn: () => put<Workflow>(`/api/workflows/${selectedID}`, {
      name, description, status,
      nodes: nodes.map(toStoreNode),
      edges: edges.map(toStoreEdge),
    }),
    onSuccess: () => {
      toast.success('Сценарий сохранён как новая версия')
      setDirty(false)
      void queryClient.invalidateQueries({ queryKey: ['workflow', selectedID] })
      void queryClient.invalidateQueries({ queryKey: ['workflows'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось сохранить сценарий'),
  })

  const create = useMutation({
    mutationFn: () => post<Workflow>('/api/workflows', {
      name: 'Новый сценарий', description: '', status: 'draft',
      nodes: [
        { node_key: 'start', node_type: 'start', config_json: '{}', position_x: 80, position_y: 180 },
        { node_key: 'end', node_type: 'end', config_json: '{}', position_x: 620, position_y: 180 },
      ],
      edges: [{ edge_key: 'e1', source_key: 'start', target_key: 'end', condition_json: '{}' }],
    }),
    onSuccess: (workflow) => {
      setSelectedID(workflow.id)
      void queryClient.invalidateQueries({ queryKey: ['workflows'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось создать сценарий'),
  })

  const remove = useMutation({
    mutationFn: () => del(`/api/workflows/${selectedID}`),
    onSuccess: () => {
      toast.success('Сценарий архивирован')
      setSelectedID(null)
      void queryClient.invalidateQueries({ queryKey: ['workflows'] })
    },
    onError: (error) => toast.error(error instanceof Error ? error.message : 'Не удалось архивировать сценарий'),
  })

  const addNode = (type: string) => {
    const meta = nodeMeta[type]!
    const key = `${type}_${Date.now().toString(36)}`
    const node: FlowNode = {
      id: key,
      type: 'workflow',
      position: { x: 240 + Math.random() * 220, y: 100 + Math.random() * 200 },
      data: { label: meta.label, nodeType: type, configJson: meta.config },
    }
    setNodes((current) => [...current, node])
    setDirty(true)
  }

  const onConnect = (connection: Connection) => {
    if (!connection.source || !connection.target) return
    setEdges((current) => addEdge({ ...connection, id: `e_${Date.now()}`, type: 'smoothstep', markerEnd: { type: MarkerType.ArrowClosed }, style: { stroke: 'rgb(var(--faint))', strokeWidth: 1.3 }, data: { condition: '{}' } }, current))
    setDirty(true)
  }

  const patchSelected = (patch: Partial<FlowNodeData>) => {
    if (!selectedNode) return
    setNodes((current) => current.map((node) => node.id === selectedNode.id ? { ...node, data: { ...node.data, ...patch } } : node))
    setSelectedNode((current) => current ? { ...current, data: { ...current.data, ...patch } } : current)
    setDirty(true)
  }

  const selectedConfig = React.useMemo(() => {
    if (!selectedNode) return null
    try {
      return JSON.parse(selectedNode.data.configJson) as Record<string, unknown>
    } catch {
      return null
    }
  }, [selectedNode])

  return (
    <div className="animate-fade-up">
      <PageHeader
        title="Конструктор сценариев"
        description="Визуальные последовательности с ожиданиями, проверкой ответа и защитными условиями."
        actions={
          <>
            <Button size="sm" variant="secondary" onClick={() => create.mutate()}><Plus className="h-3.5 w-3.5" /> Новый сценарий</Button>
            <Button size="sm" variant="primary" disabled={!selectedID || !dirty} loading={save.isPending} onClick={() => save.mutate()}><Save className="h-3.5 w-3.5" /> Сохранить</Button>
          </>
        }
      />

      <div className="grid gap-4 xl:grid-cols-[260px_1fr]">
        <Card className="h-fit overflow-hidden">
          <div className="border-b border-line px-3 py-2 text-[11px] font-semibold">Сценарии</div>
          {list.isLoading ? <div className="p-3"><Skeleton className="h-24" /></div> : list.data?.length ? (
            <div className="max-h-[560px] overflow-y-auto">
              {list.data.map((workflow) => (
                <button
                  key={workflow.id}
                  onClick={() => { if (dirty && !confirm('Несохранённые изменения будут потеряны. Продолжить?')) return; setSelectedID(workflow.id) }}
                  className={cn('w-full border-b border-line/60 px-3 py-2.5 text-left last:border-0 hover:bg-elevated/60', selectedID === workflow.id && 'bg-elevated')}
                >
                  <div className="flex items-center justify-between gap-2">
                    <span className="truncate text-[11.5px] font-semibold">{workflow.name}</span>
                    <Badge variant={workflow.status === 'active' ? 'success' : 'default'}>{workflow.status}</Badge>
                  </div>
                  <div className="mt-0.5 text-[9.5px] text-faint">v{workflow.current_version} · {workflow.updated_at ? formatDateTime(workflow.updated_at, timezone) : ''}</div>
                </button>
              ))}
            </div>
          ) : <EmptyState className="py-8" title="Сценариев нет" description="Создайте сценарий или запустите мастер кампании." />}
        </Card>

        <div className="space-y-3">
          {detail.isLoading ? <Skeleton className="h-[620px]" /> : !detail.data ? (
            <Card><EmptyState icon={<WorkflowIcon className="h-4 w-4" />} title="Выберите сценарий" /></Card>
          ) : (
            <>
              <Card className="p-3">
                <div className="grid grid-cols-[1fr_1fr_120px_auto] gap-2">
                  <Field label="Название"><Input value={name} onChange={(event) => { setName(event.target.value); setDirty(true) }} /></Field>
                  <Field label="Описание"><Input value={description} onChange={(event) => { setDescription(event.target.value); setDirty(true) }} /></Field>
                  <Field label="Статус">
                    <NativeSelect value={status} onChange={(event) => { setStatus(event.target.value); setDirty(true) }}>
                      <option value="draft">Черновик</option>
                      <option value="active">Активный</option>
                    </NativeSelect>
                  </Field>
                  <div className="flex items-end">
                    <Button size="sm" variant="ghost" className="text-danger" onClick={() => { if (confirm('Архивировать сценарий?')) remove.mutate() }}><Trash2 className="h-3.5 w-3.5" /></Button>
                  </div>
                </div>
              </Card>

              <div className="grid gap-3 xl:grid-cols-[1fr_280px]">
                <Card className="h-[560px] overflow-hidden p-0">
                  <ReactFlow
                    nodes={nodes}
                    edges={edges}
                    onNodesChange={(changes) => { onNodesChange(changes); setDirty(true) }}
                    onEdgesChange={(changes) => { onEdgesChange(changes); setDirty(true) }}
                    onConnect={onConnect}
                    onNodeClick={(_, node) => setSelectedNode(node as FlowNode)}
                    onPaneClick={() => setSelectedNode(null)}
                    nodeTypes={nodeTypes}
                    fitView
                    deleteKeyCode={['Backspace', 'Delete']}
                    proOptions={{ hideAttribution: true }}
                    className="!bg-elevated/20"
                  >
                    <Background gap={20} size={1} color="rgb(var(--line))" />
                    <MiniMap className="!border !border-line !bg-surface" nodeColor="rgb(var(--faint))" maskColor="rgba(0,0,0,0.08)" />
                    <Controls className="!border !border-line !bg-surface !shadow-none" />
                  </ReactFlow>
                </Card>

                <div className="space-y-3">
                  <Card className="p-3">
                    <div className="eyebrow mb-2">Добавить блок</div>
                    <div className="grid grid-cols-2 gap-1.5">
                      {Object.entries(nodeMeta).filter(([type]) => !['start', 'end'].includes(type)).map(([type, meta]) => {
                        const Icon = meta.icon
                        return (
                          <button key={type} onClick={() => addNode(type)} className="flex items-center gap-1.5 rounded-md border border-line px-2 py-1.5 text-left text-[10px] hover:border-accent/40 hover:bg-accent/[0.03]">
                            <Icon className="h-3 w-3 text-faint" /> {meta.label}
                          </button>
                        )
                      })}
                    </div>
                  </Card>

                  <Card className="p-3">
                    <div className="eyebrow mb-2">Настройка блока</div>
                    {selectedNode ? (
                      <div className="space-y-3">
                        <Field label="Название"><Input value={selectedNode.data.label} onChange={(event) => patchSelected({ label: event.target.value })} /></Field>
                        <div className="text-[10px] text-faint">{selectedNode.data.nodeType}</div>
                        {selectedNode.data.nodeType === 'send_email' ? (
                          <div className="space-y-2">
                            <Field label="Шаблон A">
                              <NativeSelect
                                value={String(selectedConfig?.template_id ?? 0)}
                                onChange={(event) => patchSelected({ configJson: JSON.stringify({ ...selectedConfig, template_id: Number(event.target.value) }) })}
                              >
                                <option value="0">Не выбран</option>
                                {templates.data?.map((template) => <option key={template.id} value={template.id}>{template.name}</option>)}
                              </NativeSelect>
                            </Field>
                            <Field label="A/B шаблон B" hint="Оставьте 0, чтобы отключить A/B">
                              <NativeSelect
                                value={String(selectedConfig?.ab_template_id ?? 0)}
                                onChange={(event) => patchSelected({ configJson: JSON.stringify({ ...selectedConfig, ab_template_id: Number(event.target.value), ab_split: Number(selectedConfig?.ab_split ?? 50) }) })}
                              >
                                <option value="0">Без A/B</option>
                                {templates.data?.filter((template) => template.id !== Number(selectedConfig?.template_id ?? 0)).map((template) => <option key={template.id} value={template.id}>{template.name}</option>)}
                              </NativeSelect>
                            </Field>
                            {Number(selectedConfig?.ab_template_id ?? 0) > 0 ? (
                              <Field label="Доля A, %" hint="1–99; распределение детерминированное по контакту">
                                <Input type="number" min={1} max={99} value={Number(selectedConfig?.ab_split ?? 50)} onChange={(event) => patchSelected({ configJson: JSON.stringify({ ...selectedConfig, ab_split: Math.max(1, Math.min(99, Number(event.target.value))) }) })} />
                              </Field>
                            ) : null}
                            <label className="flex cursor-pointer items-center gap-2 rounded-md border border-line px-2.5 py-2 text-[10px] text-muted">
                              <Checkbox
                                checked={Boolean(selectedConfig?.use_ai_draft)}
                                onCheckedChange={(checked) => patchSelected({ configJson: JSON.stringify({ ...selectedConfig, use_ai_draft: Boolean(checked) }) })}
                              />
                              Использовать согласованный ИИ-черновик вместо шаблона
                            </label>
                          </div>
                        ) : null}
                        {selectedNode.data.nodeType === 'ai_generate' ? (
                          <Field label="Промпт" hint="Генерация выполняется при запуске кампании и требует согласования">
                            <NativeSelect
                              value={String(selectedConfig?.prompt_id ?? 0)}
                              onChange={(event) => patchSelected({ configJson: JSON.stringify({ ...selectedConfig, prompt_id: Number(event.target.value) }) })}
                            >
                              <option value="0">Не выбран</option>
                              {prompts.data?.map((prompt) => <option key={prompt.id} value={prompt.id}>{prompt.name}</option>)}
                            </NativeSelect>
                          </Field>
                        ) : null}
                        {selectedNode.data.nodeType === 'wait' ? (
                          <Field label="Дней ожидания">
                            <Input type="number" min={0} max={60} value={Number(selectedConfig?.days ?? 0)} onChange={(event) => patchSelected({ configJson: JSON.stringify({ ...selectedConfig, days: Number(event.target.value) }) })} />
                          </Field>
                        ) : null}
                        {selectedNode.data.nodeType === 'condition' ? (
                          <div className="space-y-2">
                            <Field label="Поле">
                              <NativeSelect value={String(selectedConfig?.field ?? 'status')} onChange={(event) => patchSelected({ configJson: JSON.stringify({ ...selectedConfig, field: event.target.value }) })}>
                                <option value="status">Статус</option>
                                <option value="permission">Разрешение</option>
                                <option value="company">Компания</option>
                                <option value="tag">Тег</option>
                              </NativeSelect>
                            </Field>
                            <Field label="Значение">
                              <Input value={String(selectedConfig?.value ?? '')} onChange={(event) => patchSelected({ configJson: JSON.stringify({ ...selectedConfig, value: event.target.value }) })} />
                            </Field>
                          </div>
                        ) : null}
                        <Field label="config_json" hint="Дополнительные параметры блока">
                          <Textarea
                            value={selectedNode.data.configJson}
                            rows={5}
                            onChange={(event) => patchSelected({ configJson: event.target.value })}
                            className="font-mono text-[10px]"
                          />
                        </Field>
                      </div>
                    ) : (
                      <p className="py-3 text-center text-[10.5px] text-faint">Выберите блок на холсте</p>
                    )}
                  </Card>

                  <div className="rounded-md border border-line bg-elevated/40 px-3 py-2 text-[9.5px] leading-relaxed text-faint">
                    Соединяйте блоки перетаскиванием от правой точки к левой. Условия используют ветки true/false:
                    укажите branch в condition_json ребра.
                  </div>
                </div>
              </div>
            </>
          )}
        </div>
      </div>
    </div>
  )
}

function toFlowNode(node: WorkflowNode): FlowNode {
  return {
    id: node.node_key,
    type: 'workflow',
    position: { x: node.position_x, y: node.position_y },
    data: { label: nodeMeta[node.node_type]?.label ?? node.node_type, nodeType: node.node_type, configJson: node.config_json || '{}' },
  }
}

function toFlowEdge(edge: WorkflowEdge): Edge {
  return {
    id: edge.edge_key,
    source: edge.source_key,
    target: edge.target_key,
    type: 'smoothstep',
    markerEnd: { type: MarkerType.ArrowClosed },
    style: { stroke: 'rgb(var(--faint))', strokeWidth: 1.3 },
    data: { condition: edge.condition_json },
  }
}

function toStoreNode(node: FlowNode): WorkflowNode {
  return {
    node_key: node.id,
    node_type: node.data.nodeType,
    config_json: node.data.configJson || '{}',
    position_x: node.position.x,
    position_y: node.position.y,
  }
}

function toStoreEdge(edge: Edge): WorkflowEdge {
  return {
    edge_key: edge.id,
    source_key: edge.source,
    target_key: edge.target,
    condition_json: (edge.data?.condition as string) || '{}',
  }
}
