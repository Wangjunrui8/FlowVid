<script setup lang="ts">
import { computed, onBeforeUnmount, onMounted, reactive, ref, watch } from "vue";
import { apiGet, apiPatch, apiPost, apiPut } from "./api";

type NodeType = "text" | "image" | "video" | "audio" | "generic";
type NodeStatus = "idle" | "queued" | "running" | "success" | "error" | "cancelled";

interface NodeResult {
  kind: "text" | "media";
  value: string;
  mediaUrl?: string;
}

interface NodeData {
  id: string;
  type: NodeType;
  title: string;
  x: number;
  y: number;
  width: number;
  height: number;
  params: {
    prompt: string;
  };
  status: NodeStatus;
  result?: NodeResult;
  locked?: boolean;
  taskId?: string;
}

interface BackendUser {
  id: string;
  name: string;
  role: string;
}

interface BackendProject {
  id: string;
  name: string;
  ownerId: string;
}

interface BackendNode {
  id: string;
  type: NodeType;
  title: string;
  x: number;
  y: number;
  width: number;
  height: number;
  params: {
    prompt: string;
  };
  locked?: boolean;
}

interface BackendEdge {
  id: string;
  from: string;
  to: string;
}

interface BackendCanvas {
  projectId: string;
  nodes: BackendNode[];
  edges: BackendEdge[];
  updatedAt: string;
}

interface BackendTaskOutput {
  summary: string;
  mediaUrl?: string;
}

interface BackendTask {
  id: string;
  projectId: string;
  nodeId: string;
  status: NodeStatus;
  input: {
    nodeId: string;
    nodeType: NodeType;
    prompt: string;
    dependencies: string[];
  };
  output?: BackendTaskOutput;
  attempts: number;
  maxAttempts: number;
}

interface EdgeData {
  id: string;
  from: string;
  to: string;
}

interface GroupData {
  id: string;
  title: string;
  nodeIds: string[];
}

interface GuideLine {
  axis: "x" | "y";
  value: number;
}

const contentOrigin = { x: 5000, y: 5000 };
const contentSize = 10000;
const gridSize = 40;

const viewportRef = ref<HTMLDivElement | null>(null);

const initialNodes: NodeData[] = [
  {
    id: "n1",
    type: "text",
    title: "故事梗概",
    x: -320,
    y: -140,
    width: 240,
    height: 150,
    params: { prompt: "生成一段 30 秒短片的故事梗概。" },
    status: "idle",
  },
  {
    id: "n2",
    type: "image",
    title: "场景概念图",
    x: 40,
    y: -160,
    width: 230,
    height: 150,
    params: { prompt: "夜色城市、霓虹灯、雨后反光。" },
    status: "idle",
  },
  {
    id: "n3",
    type: "audio",
    title: "旁白配音",
    x: -300,
    y: 120,
    width: 220,
    height: 140,
    params: { prompt: "温柔女声，语速中等，情绪克制。" },
    status: "idle",
  },
  {
    id: "n4",
    type: "video",
    title: "图生视频",
    x: 60,
    y: 120,
    width: 240,
    height: 150,
    params: { prompt: "慢速推镜，雨夜街道氛围。" },
    status: "idle",
  },
];

const initialEdges: EdgeData[] = [
  { id: "e1", from: "n1", to: "n2" },
  { id: "e2", from: "n2", to: "n4" },
  { id: "e3", from: "n3", to: "n4" },
];

const nodes = ref<NodeData[]>([]);
const edges = ref<EdgeData[]>([]);

const groups = ref<GroupData[]>([]);
const selectedNodeIds = ref<string[]>([]);
const selectedGroupId = ref<string | null>(null);

const viewState = reactive({
  scale: 1,
  panX: 600,
  panY: 360,
  isPanning: false,
  spacePressed: false,
});

const selectionBox = reactive({
  active: false,
  start: { x: 0, y: 0 },
  end: { x: 0, y: 0 },
});

const dragState = reactive({
  active: false,
  nodeIds: [] as string[],
  start: { x: 0, y: 0 },
  origins: new Map<string, { x: number; y: number }>(),
  altKey: false,
});

const groupDrag = reactive({
  active: false,
  groupId: "",
  start: { x: 0, y: 0 },
  origins: new Map<string, { x: number; y: number }>(),
});

const connection = reactive({
  active: false,
  fromId: "",
  to: { x: 0, y: 0 },
});

const guides = ref<GuideLine[]>([]);
const snapToGrid = ref(true);
const bulkPrompt = ref("");
const bulkType = ref<NodeType>("text");
const editor = reactive({
  title: "",
  type: "text" as NodeType,
  prompt: "",
});

const clipboard = reactive({
  nodes: [] as NodeData[],
  edges: [] as EdgeData[],
});

const tasks = ref<BackendTask[]>([]);
const userId = ref("");
const projectId = ref("");
const projectName = ref("");
const statusMessage = ref("连接中...");
const syncState = ref<"idle" | "saving" | "error">("idle");
const syncError = ref("");
const isHydrating = ref(true);
let pollTimer: number | null = null;
let saveTimer: number | null = null;
let lastSnapshot = "";

const statusColor: Record<NodeStatus, string> = {
  idle: "#6c7b8f",
  queued: "#ffb948",
  running: "#4fd1ff",
  success: "#4ade80",
  error: "#f87171",
  cancelled: "#9ca3af",
};

const nodeMap = computed(() => {
  const map = new Map<string, NodeData>();
  for (const node of nodes.value) {
    map.set(node.id, node);
  }
  return map;
});

const selectedNodes = computed(() =>
  selectedNodeIds.value
    .map((id) => nodeMap.value.get(id))
    .filter((node): node is NodeData => Boolean(node)),
);

const selectedNode = computed(() =>
  selectedNodes.value.length === 1 ? selectedNodes.value[0] : null,
);

const statusLabel = computed(() => {
  if (syncState.value === "saving") {
    return "保存中...";
  }
  if (syncState.value === "error") {
    return syncError.value ? `保存失败：${syncError.value}` : "保存失败";
  }
  return statusMessage.value;
});

watch(selectedNode, (node) => {
  if (!node) {
    editor.title = "";
    editor.prompt = "";
    editor.type = "text";
    return;
  }
  editor.title = node.title;
  editor.prompt = node.params.prompt;
  editor.type = node.type;
});

watch(
  () => editor.title,
  (value) => {
    if (selectedNode.value) {
      selectedNode.value.title = value;
    }
  },
);

watch(
  () => editor.prompt,
  (value) => {
    if (selectedNode.value) {
      selectedNode.value.params.prompt = value;
    }
  },
);

watch(
  () => editor.type,
  (value) => {
    if (selectedNode.value) {
      selectedNode.value.type = value;
    }
  },
);

function cloneInitialNodes() {
  return initialNodes.map((node) => ({
    ...node,
    params: { ...node.params },
    status: "idle" as NodeStatus,
    result: undefined,
    taskId: undefined,
  }));
}

function cloneInitialEdges() {
  return initialEdges.map((edge) => ({ ...edge }));
}

function toBackendNode(node: NodeData): BackendNode {
  return {
    id: node.id,
    type: node.type,
    title: node.title,
    x: node.x,
    y: node.y,
    width: node.width,
    height: node.height,
    params: { prompt: node.params.prompt },
    locked: Boolean(node.locked),
  };
}

function buildSnapshot() {
  return JSON.stringify({
    nodes: nodes.value.map(toBackendNode),
    edges: edges.value,
  });
}

function updateSnapshot() {
  lastSnapshot = buildSnapshot();
}

async function saveCanvas() {
  if (!projectId.value || !userId.value) return;
  syncState.value = "saving";
  syncError.value = "";
  try {
    await apiPut<BackendCanvas>(
      `/projects/${projectId.value}/canvas`,
      {
        nodes: nodes.value.map(toBackendNode),
        edges: edges.value,
      },
      userId.value,
    );
    syncState.value = "idle";
  } catch (err) {
    syncState.value = "error";
    syncError.value = err instanceof Error ? err.message : "未知错误";
  }
}

function scheduleSave() {
  if (isHydrating.value) return;
  if (saveTimer) {
    window.clearTimeout(saveTimer);
  }
  saveTimer = window.setTimeout(() => {
    void saveCanvas();
  }, 600);
}

watch(
  () => [nodes.value, edges.value],
  () => {
    if (isHydrating.value) return;
    const snapshot = buildSnapshot();
    if (snapshot === lastSnapshot) return;
    lastSnapshot = snapshot;
    scheduleSave();
  },
  { deep: true },
);

function applyCanvas(canvas: BackendCanvas) {
  nodes.value = canvas.nodes.map((node) => ({
    ...node,
    params: { ...node.params },
    status: "idle",
    result: undefined,
    taskId: undefined,
  }));
  edges.value = canvas.edges.map((edge) => ({ ...edge }));
  setSelection([]);
  updateSnapshot();
}

async function ensureBootstrap() {
  const storedUserId = localStorage.getItem("flowvid.userId") || "";
  const storedProjectId = localStorage.getItem("flowvid.projectId") || "";

  let user: BackendUser | null = null;
  if (storedUserId) {
    try {
      user = await apiGet<BackendUser>(`/users/${storedUserId}`);
    } catch {
      user = null;
    }
  }
  if (!user) {
    user = await apiPost<BackendUser>("/users", {
      name: "Demo 用户",
      role: "creator",
    });
    localStorage.setItem("flowvid.userId", user.id);
  }
  userId.value = user.id;

  let project: BackendProject | null = null;
  if (storedProjectId) {
    try {
      project = await apiGet<BackendProject>(`/projects/${storedProjectId}`);
    } catch {
      project = null;
    }
  }
  if (!project) {
    project = await apiPost<BackendProject>("/projects", {
      name: "默认项目",
      ownerId: user.id,
    });
    localStorage.setItem("flowvid.projectId", project.id);
  }
  projectId.value = project.id;
  projectName.value = project.name;

  const canvas = await apiGet<BackendCanvas>(`/projects/${project.id}/canvas`);
  if (canvas.nodes.length === 0 && canvas.edges.length === 0) {
    nodes.value = cloneInitialNodes();
    edges.value = cloneInitialEdges();
    updateSnapshot();
    await saveCanvas();
  } else {
    applyCanvas(canvas);
  }
}

async function bootstrap() {
  statusMessage.value = "连接中...";
  let booted = false;
  try {
    await ensureBootstrap();
    await refreshTasks();
    statusMessage.value = "已连接";
    booted = true;
  } catch (err) {
    statusMessage.value =
      err instanceof Error ? `连接失败：${err.message}` : "连接失败";
  } finally {
    isHydrating.value = false;
  }
  if (booted) {
    if (pollTimer) {
      window.clearInterval(pollTimer);
    }
    pollTimer = window.setInterval(() => {
      void refreshTasks();
    }, 1500);
  }
}

function applyTasks(taskList: BackendTask[]) {
  const latestByNode = new Map<string, BackendTask>();
  for (const task of taskList) {
    if (!latestByNode.has(task.nodeId)) {
      latestByNode.set(task.nodeId, task);
    }
  }

  for (const node of nodes.value) {
    const task = latestByNode.get(node.id);
    if (!task) {
      node.status = "idle";
      node.result = undefined;
      node.taskId = undefined;
      continue;
    }
    node.status = task.status || "idle";
    node.taskId = task.id;
    if (task.output && (task.status === "success" || task.status === "error" || task.status === "cancelled")) {
      if (task.output.mediaUrl) {
        node.result = {
          kind: "media",
          value: task.output.summary || "媒体输出已生成",
          mediaUrl: task.output.mediaUrl,
        };
      } else {
        node.result = {
          kind: "text",
          value: task.output.summary || "任务已完成",
        };
      }
    } else if (task.status === "running" || task.status === "queued") {
      node.result = undefined;
    }
  }
}

async function refreshTasks() {
  if (!projectId.value) return;
  try {
    const list = await apiGet<BackendTask[]>(`/projects/${projectId.value}/tasks`);
    tasks.value = list;
    applyTasks(list);
    statusMessage.value = "已连接";
  } catch {
    // ignore polling errors for now
  }
}

async function runNodesBackend(targetIds: string[]) {
  if (!projectId.value || !userId.value || targetIds.length === 0) return;
  try {
    const response = await apiPost<{ tasks: BackendTask[] }>(
      `/projects/${projectId.value}/tasks/run`,
      { nodeIds: targetIds },
      userId.value,
    );
    tasks.value = response.tasks;
    applyTasks(response.tasks);
    await refreshTasks();
  } catch (err) {
    statusMessage.value = err instanceof Error ? `运行失败：${err.message}` : "运行失败";
  }
}

async function cancelTasks() {
  const active = tasks.value.filter(
    (task) => task.status === "queued" || task.status === "running",
  );
  if (!active.length) return;
  await Promise.all(
    active.map((task) =>
      apiPatch(
        `/tasks/${task.id}/status`,
        {
          status: "cancelled",
          summary: "已取消",
        },
        userId.value,
      ),
    ),
  );
  await refreshTasks();
}

const groupBoxes = computed(() =>
  groups.value
    .map((group) => {
      const groupNodes = group.nodeIds
        .map((id) => nodeMap.value.get(id))
        .filter((node): node is NodeData => Boolean(node));
      if (!groupNodes.length) return null;
      const padding = 24;
      const minX = Math.min(...groupNodes.map((node) => node.x)) - padding;
      const minY = Math.min(...groupNodes.map((node) => node.y)) - padding;
      const maxX =
        Math.max(...groupNodes.map((node) => node.x + node.width)) + padding;
      const maxY =
        Math.max(...groupNodes.map((node) => node.y + node.height)) + padding;
      return {
        id: group.id,
        title: group.title,
        x: minX,
        y: minY,
        width: maxX - minX,
        height: maxY - minY,
      };
    })
    .filter((group): group is NonNullable<typeof group> => Boolean(group)),
);

const edgePaths = computed(() =>
  edges.value
    .map((edge) => {
      const fromNode = nodeMap.value.get(edge.from);
      const toNode = nodeMap.value.get(edge.to);
      if (!fromNode || !toNode) return null;
      const from = getHandlePosition(fromNode, "output");
      const to = getHandlePosition(toNode, "input");
      return {
        id: edge.id,
        path: buildBezierPath(from, to),
      };
    })
    .filter((edge): edge is NonNullable<typeof edge> => Boolean(edge)),
);

const connectionPath = computed(() => {
  if (!connection.active) return null;
  const fromNode = nodeMap.value.get(connection.fromId);
  if (!fromNode) return null;
  const from = getHandlePosition(fromNode, "output");
  const to = {
    x: connection.to.x + contentOrigin.x,
    y: connection.to.y + contentOrigin.y,
  };
  return buildBezierPath(from, to);
});

const viewportStyle = computed(() => ({
  transform: `translate(${viewState.panX}px, ${viewState.panY}px) scale(${viewState.scale})`,
}));

function screenToCanvas(clientX: number, clientY: number) {
  const rect = viewportRef.value?.getBoundingClientRect();
  if (!rect) return { x: 0, y: 0 };
  const worldX = (clientX - rect.left - viewState.panX) / viewState.scale;
  const worldY = (clientY - rect.top - viewState.panY) / viewState.scale;
  return { x: worldX - contentOrigin.x, y: worldY - contentOrigin.y };
}

function canvasToWorld(point: { x: number; y: number }) {
  return { x: point.x + contentOrigin.x, y: point.y + contentOrigin.y };
}

function buildBezierPath(from: { x: number; y: number }, to: { x: number; y: number }) {
  const distance = Math.abs(to.x - from.x);
  const control = Math.max(80, distance * 0.5);
  return `M ${from.x} ${from.y} C ${from.x + control} ${from.y} ${to.x - control} ${to.y} ${to.x} ${to.y}`;
}

function getHandlePosition(node: NodeData, type: "input" | "output") {
  const local = {
    x: node.x + (type === "input" ? 0 : node.width),
    y: node.y + node.height / 2,
  };
  return canvasToWorld(local);
}

function isSelected(id: string) {
  return selectedNodeIds.value.includes(id);
}

function setSelection(ids: string[], groupId: string | null = null) {
  selectedNodeIds.value = Array.from(new Set(ids));
  selectedGroupId.value = groupId;
}

function toggleSelection(id: string) {
  const set = new Set(selectedNodeIds.value);
  if (set.has(id)) {
    set.delete(id);
  } else {
    set.add(id);
  }
  selectedNodeIds.value = Array.from(set);
  selectedGroupId.value = null;
}

function onNodePointerDown(node: NodeData, event: PointerEvent) {
  event.stopPropagation();
  if (event.button !== 0) return;

  if (event.shiftKey) {
    toggleSelection(node.id);
  } else if (!isSelected(node.id)) {
    setSelection([node.id]);
  }

  if (node.locked) return;

  dragState.active = true;
  dragState.nodeIds = selectedNodeIds.value.length
    ? selectedNodeIds.value
    : [node.id];
  dragState.start = screenToCanvas(event.clientX, event.clientY);
  dragState.origins = new Map(
    dragState.nodeIds.map((id) => {
      const data = nodeMap.value.get(id);
      return [id, data ? { x: data.x, y: data.y } : { x: 0, y: 0 }];
    }),
  );
  dragState.altKey = event.altKey;
  guides.value = [];
}

function onGroupPointerDown(groupId: string, event: PointerEvent) {
  event.stopPropagation();
  if (event.button !== 0) return;
  const group = groups.value.find((item) => item.id === groupId);
  if (!group) return;
  setSelection(group.nodeIds, group.id);
  groupDrag.active = true;
  groupDrag.groupId = groupId;
  groupDrag.start = screenToCanvas(event.clientX, event.clientY);
  groupDrag.origins = new Map(
    group.nodeIds.map((id) => {
      const data = nodeMap.value.get(id);
      return [id, data ? { x: data.x, y: data.y } : { x: 0, y: 0 }];
    }),
  );
}

function onViewportPointerDown(event: PointerEvent) {
  if (event.button !== 0) return;
  if (viewState.spacePressed) {
    startPan(event);
    return;
  }
  if (connection.active) {
    connection.active = false;
  }
  selectionBox.active = true;
  selectionBox.start = screenToCanvas(event.clientX, event.clientY);
  selectionBox.end = { ...selectionBox.start };
  setSelection([]);
}

function onViewportPointerMove(event: PointerEvent) {
  if (viewState.isPanning) {
    updatePan(event);
    return;
  }
  if (dragState.active) {
    updateDrag(event);
    return;
  }
  if (groupDrag.active) {
    updateGroupDrag(event);
    return;
  }
  if (connection.active) {
    connection.to = screenToCanvas(event.clientX, event.clientY);
    return;
  }
  if (selectionBox.active) {
    selectionBox.end = screenToCanvas(event.clientX, event.clientY);
  }
}

function onViewportPointerUp(event: PointerEvent) {
  if (viewState.isPanning) {
    endPan(event);
  }
  if (dragState.active) {
    dragState.active = false;
    guides.value = [];
  }
  if (groupDrag.active) {
    groupDrag.active = false;
  }
  if (connection.active) {
    connection.active = false;
  }
  if (selectionBox.active) {
    finalizeSelection();
  }
}

const panState = reactive({
  lastPoint: { x: 0, y: 0 },
  lastTime: 0,
  velocity: { x: 0, y: 0 },
  inertiaId: 0 as number | null,
});

function startPan(event: PointerEvent) {
  viewState.isPanning = true;
  panState.lastPoint = { x: event.clientX, y: event.clientY };
  panState.lastTime = performance.now();
  panState.velocity = { x: 0, y: 0 };
  if (panState.inertiaId) {
    cancelAnimationFrame(panState.inertiaId);
    panState.inertiaId = null;
  }
}

function updatePan(event: PointerEvent) {
  const now = performance.now();
  const dx = event.clientX - panState.lastPoint.x;
  const dy = event.clientY - panState.lastPoint.y;
  viewState.panX += dx;
  viewState.panY += dy;

  const dt = Math.max(16, now - panState.lastTime);
  panState.velocity = { x: dx / dt, y: dy / dt };
  panState.lastPoint = { x: event.clientX, y: event.clientY };
  panState.lastTime = now;
}

function endPan(event: PointerEvent) {
  viewState.isPanning = false;
  const velocity = { ...panState.velocity };
  const decay = 0.92;

  const step = () => {
    velocity.x *= decay;
    velocity.y *= decay;
    viewState.panX += velocity.x * 16;
    viewState.panY += velocity.y * 16;
    if (Math.abs(velocity.x) > 0.01 || Math.abs(velocity.y) > 0.01) {
      panState.inertiaId = requestAnimationFrame(step);
    } else {
      panState.inertiaId = null;
    }
  };

  if (Math.abs(velocity.x) > 0.01 || Math.abs(velocity.y) > 0.01) {
    panState.inertiaId = requestAnimationFrame(step);
  }
}

function updateDrag(event: PointerEvent) {
  const current = screenToCanvas(event.clientX, event.clientY);
  let deltaX = current.x - dragState.start.x;
  let deltaY = current.y - dragState.start.y;

  const snapResult = applySnap(deltaX, deltaY, dragState.nodeIds, event.altKey);
  deltaX = snapResult.deltaX;
  deltaY = snapResult.deltaY;
  guides.value = snapResult.guides;

  for (const nodeId of dragState.nodeIds) {
    const origin = dragState.origins.get(nodeId);
    const node = nodeMap.value.get(nodeId);
    if (!origin || !node || node.locked) continue;
    node.x = origin.x + deltaX;
    node.y = origin.y + deltaY;
  }
}

function updateGroupDrag(event: PointerEvent) {
  const current = screenToCanvas(event.clientX, event.clientY);
  const deltaX = current.x - groupDrag.start.x;
  const deltaY = current.y - groupDrag.start.y;
  for (const [id, origin] of groupDrag.origins.entries()) {
    const node = nodeMap.value.get(id);
    if (!node || node.locked) continue;
    node.x = origin.x + deltaX;
    node.y = origin.y + deltaY;
  }
}

function applySnap(
  deltaX: number,
  deltaY: number,
  movingIds: string[],
  altKey: boolean,
) {
  const guidesResult: GuideLine[] = [];
  if (movingIds.length === 0) {
    return { deltaX, deltaY, guides: guidesResult };
  }

  const primary = nodeMap.value.get(movingIds[0]);
  if (!primary) {
    return { deltaX, deltaY, guides: guidesResult };
  }

  const otherNodes = nodes.value.filter((node) => !movingIds.includes(node.id));

  let snapX: number | null = null;
  let snapY: number | null = null;
  let snapDistX = Infinity;
  let snapDistY = Infinity;
  const threshold = 6 / viewState.scale;

  const anchorsX = [
    { offset: 0 },
    { offset: primary.width / 2 },
    { offset: primary.width },
  ];
  const anchorsY = [
    { offset: 0 },
    { offset: primary.height / 2 },
    { offset: primary.height },
  ];

  for (const other of otherNodes) {
    const candidatesX = [
      other.x,
      other.x + other.width / 2,
      other.x + other.width,
    ];
    const candidatesY = [
      other.y,
      other.y + other.height / 2,
      other.y + other.height,
    ];

    for (const anchor of anchorsX) {
      const target = primary.x + deltaX + anchor.offset;
      for (const candidate of candidatesX) {
        const dist = Math.abs(target - candidate);
        if (dist < threshold && dist < snapDistX) {
          snapDistX = dist;
          snapX = candidate - (primary.x + anchor.offset);
        }
      }
    }

    for (const anchor of anchorsY) {
      const target = primary.y + deltaY + anchor.offset;
      for (const candidate of candidatesY) {
        const dist = Math.abs(target - candidate);
        if (dist < threshold && dist < snapDistY) {
          snapDistY = dist;
          snapY = candidate - (primary.y + anchor.offset);
        }
      }
    }
  }

  if (!altKey && snapToGrid.value) {
    const gridX = Math.round((primary.x + deltaX) / gridSize) * gridSize;
    const gridY = Math.round((primary.y + deltaY) / gridSize) * gridSize;
    if (Math.abs(gridX - (primary.x + deltaX)) < threshold && snapDistX > threshold) {
      snapX = gridX - primary.x;
    }
    if (Math.abs(gridY - (primary.y + deltaY)) < threshold && snapDistY > threshold) {
      snapY = gridY - primary.y;
    }
  }

  if (snapX !== null) {
    deltaX = snapX;
    guidesResult.push({ axis: "x", value: primary.x + deltaX });
  }
  if (snapY !== null) {
    deltaY = snapY;
    guidesResult.push({ axis: "y", value: primary.y + deltaY });
  }

  return { deltaX, deltaY, guides: guidesResult };
}

function finalizeSelection() {
  selectionBox.active = false;
  const minX = Math.min(selectionBox.start.x, selectionBox.end.x);
  const maxX = Math.max(selectionBox.start.x, selectionBox.end.x);
  const minY = Math.min(selectionBox.start.y, selectionBox.end.y);
  const maxY = Math.max(selectionBox.start.y, selectionBox.end.y);
  const selected = nodes.value.filter((node) => {
    const centerX = node.x + node.width / 2;
    const centerY = node.y + node.height / 2;
    return centerX >= minX && centerX <= maxX && centerY >= minY && centerY <= maxY;
  });
  setSelection(selected.map((node) => node.id));
}

function onWheel(event: WheelEvent) {
  event.preventDefault();
  const zoom = Math.exp(-event.deltaY * 0.001);
  const nextScale = Math.min(2.2, Math.max(0.3, viewState.scale * zoom));
  const rect = viewportRef.value?.getBoundingClientRect();
  if (!rect) return;
  const cursorX = event.clientX - rect.left;
  const cursorY = event.clientY - rect.top;
  const worldX = (cursorX - viewState.panX) / viewState.scale;
  const worldY = (cursorY - viewState.panY) / viewState.scale;
  viewState.scale = nextScale;
  viewState.panX = cursorX - worldX * viewState.scale;
  viewState.panY = cursorY - worldY * viewState.scale;
}

function onHandlePointerDown(node: NodeData, type: "input" | "output", event: PointerEvent) {
  event.stopPropagation();
  if (type === "output") {
    connection.active = true;
    connection.fromId = node.id;
    connection.to = screenToCanvas(event.clientX, event.clientY);
  }
}

function onHandlePointerUp(node: NodeData, type: "input" | "output", event: PointerEvent) {
  event.stopPropagation();
  if (!connection.active || type !== "input") return;
  if (connection.fromId === node.id) {
    connection.active = false;
    return;
  }
  createEdge(connection.fromId, node.id);
  connection.active = false;
}

function createEdge(fromId: string, toId: string) {
  const exists = edges.value.some((edge) => edge.from === fromId && edge.to === toId);
  if (exists) return;
  edges.value.push({ id: `e${Date.now().toString(36)}`, from: fromId, to: toId });
}

function removeSelected() {
  if (!selectedNodeIds.value.length) return;
  const set = new Set(selectedNodeIds.value);
  nodes.value = nodes.value.filter((node) => !set.has(node.id));
  edges.value = edges.value.filter(
    (edge) => !set.has(edge.from) && !set.has(edge.to),
  );
  groups.value = groups.value.filter(
    (group) => group.nodeIds.some((id) => !set.has(id)),
  );
  setSelection([]);
}

function alignNodes(direction: "left" | "center" | "right" | "top" | "middle" | "bottom") {
  if (selectedNodes.value.length < 2) return;
  if (direction === "left") {
    const target = Math.min(...selectedNodes.value.map((node) => node.x));
    selectedNodes.value.forEach((node) => (node.x = target));
  } else if (direction === "center") {
    const target =
      selectedNodes.value.reduce((sum, node) => sum + node.x + node.width / 2, 0) /
      selectedNodes.value.length;
    selectedNodes.value.forEach((node) => (node.x = target - node.width / 2));
  } else if (direction === "right") {
    const target = Math.max(
      ...selectedNodes.value.map((node) => node.x + node.width),
    );
    selectedNodes.value.forEach((node) => (node.x = target - node.width));
  } else if (direction === "top") {
    const target = Math.min(...selectedNodes.value.map((node) => node.y));
    selectedNodes.value.forEach((node) => (node.y = target));
  } else if (direction === "middle") {
    const target =
      selectedNodes.value.reduce((sum, node) => sum + node.y + node.height / 2, 0) /
      selectedNodes.value.length;
    selectedNodes.value.forEach((node) => (node.y = target - node.height / 2));
  } else if (direction === "bottom") {
    const target = Math.max(
      ...selectedNodes.value.map((node) => node.y + node.height),
    );
    selectedNodes.value.forEach((node) => (node.y = target - node.height));
  }
}

function distribute(direction: "horizontal" | "vertical") {
  if (selectedNodes.value.length < 3) return;
  if (direction === "horizontal") {
    const sorted = [...selectedNodes.value].sort((a, b) => a.x - b.x);
    const min = sorted[0].x;
    const max = sorted[sorted.length - 1].x;
    const gap = (max - min) / (sorted.length - 1);
    sorted.forEach((node, index) => (node.x = min + gap * index));
  } else {
    const sorted = [...selectedNodes.value].sort((a, b) => a.y - b.y);
    const min = sorted[0].y;
    const max = sorted[sorted.length - 1].y;
    const gap = (max - min) / (sorted.length - 1);
    sorted.forEach((node, index) => (node.y = min + gap * index));
  }
}

function createGroup() {
  if (selectedNodes.value.length < 2) return;
  const id = `g${Date.now().toString(36)}`;
  groups.value.push({
    id,
    title: `分组 ${groups.value.length + 1}`,
    nodeIds: selectedNodeIds.value,
  });
  selectedGroupId.value = id;
}

function ungroup() {
  if (!groups.value.length) return;
  if (selectedGroupId.value) {
    groups.value = groups.value.filter((group) => group.id !== selectedGroupId.value);
    selectedGroupId.value = null;
    return;
  }
  const selectedSet = new Set(selectedNodeIds.value);
  groups.value = groups.value.filter(
    (group) => !group.nodeIds.every((id) => selectedSet.has(id)),
  );
}

function toggleLock() {
  if (!selectedNodes.value.length) return;
  const shouldLock = selectedNodes.value.some((node) => !node.locked);
  selectedNodes.value.forEach((node) => (node.locked = shouldLock));
}

function applyBulkEdit() {
  if (!selectedNodes.value.length) return;
  selectedNodes.value.forEach((node) => {
    node.params.prompt = bulkPrompt.value || node.params.prompt;
    node.type = bulkType.value || node.type;
  });
}

function addNode() {
  const rect = viewportRef.value?.getBoundingClientRect();
  if (!rect) return;
  const center = screenToCanvas(rect.left + rect.width / 2, rect.top + rect.height / 2);
  const id = `n${Date.now().toString(36)}`;
  const newNode: NodeData = {
    id,
    type: bulkType.value,
    title: "新节点",
    x: center.x - 110,
    y: center.y - 70,
    width: 220,
    height: 140,
    params: { prompt: "输入提示词..." },
    status: "idle",
    result: undefined,
    taskId: undefined,
  };
  nodes.value.push(newNode);
  setSelection([id]);
}

function stopAllRuns() {
  void cancelTasks();
}

function runSelected() {
  if (!selectedNodeIds.value.length) return;
  void runNodesBackend(selectedNodeIds.value);
}

function runAll() {
  void runNodesBackend(nodes.value.map((node) => node.id));
}

function copySelection() {
  if (!selectedNodes.value.length) return;
  const selectedSet = new Set(selectedNodeIds.value);
  clipboard.nodes = selectedNodes.value.map((node) => ({
    ...node,
    id: node.id,
  }));
  clipboard.edges = edges.value.filter(
    (edge) => selectedSet.has(edge.from) && selectedSet.has(edge.to),
  );
}

function pasteSelection() {
  if (!clipboard.nodes.length) return;
  const idMap = new Map<string, string>();
  const offset = 40;
  const newNodes = clipboard.nodes.map((node) => {
    const id = `n${Date.now().toString(36)}${Math.random().toString(36).slice(2, 4)}`;
    idMap.set(node.id, id);
    return {
      ...node,
      id,
      x: node.x + offset,
      y: node.y + offset,
      status: "idle" as NodeStatus,
      result: undefined,
      taskId: undefined,
    };
  });
  const newEdges = clipboard.edges.map((edge) => ({
    id: `e${Date.now().toString(36)}${Math.random().toString(36).slice(2, 4)}`,
    from: idMap.get(edge.from) || edge.from,
    to: idMap.get(edge.to) || edge.to,
  }));
  nodes.value.push(...newNodes);
  edges.value.push(...newEdges);
  setSelection(newNodes.map((node) => node.id));
}

function nudge(dx: number, dy: number) {
  selectedNodes.value.forEach((node) => {
    if (node.locked) return;
    node.x += dx;
    node.y += dy;
  });
}

function handleKeydown(event: KeyboardEvent) {
  if (event.target instanceof HTMLInputElement || event.target instanceof HTMLTextAreaElement) {
    return;
  }
  const meta = navigator.platform.includes("Mac") ? event.metaKey : event.ctrlKey;
  if (event.key === " ") {
    viewState.spacePressed = true;
  }
  if (event.key === "Delete" || event.key === "Backspace") {
    event.preventDefault();
    removeSelected();
  }
  if (meta && event.key.toLowerCase() === "a") {
    event.preventDefault();
    setSelection(nodes.value.map((node) => node.id));
  }
  if (meta && event.key.toLowerCase() === "g" && !event.shiftKey) {
    event.preventDefault();
    createGroup();
  }
  if (meta && event.key.toLowerCase() === "g" && event.shiftKey) {
    event.preventDefault();
    ungroup();
  }
  if (meta && event.key.toLowerCase() === "l") {
    event.preventDefault();
    toggleLock();
  }
  if (meta && event.key.toLowerCase() === "c") {
    event.preventDefault();
    copySelection();
  }
  if (meta && event.key.toLowerCase() === "v") {
    event.preventDefault();
    pasteSelection();
  }
  if (event.key === "ArrowUp") {
    event.preventDefault();
    nudge(0, event.shiftKey ? -1 : -10);
  }
  if (event.key === "ArrowDown") {
    event.preventDefault();
    nudge(0, event.shiftKey ? 1 : 10);
  }
  if (event.key === "ArrowLeft") {
    event.preventDefault();
    nudge(event.shiftKey ? -1 : -10, 0);
  }
  if (event.key === "ArrowRight") {
    event.preventDefault();
    nudge(event.shiftKey ? 1 : 10, 0);
  }
}

function handleKeyup(event: KeyboardEvent) {
  if (event.key === " ") {
    viewState.spacePressed = false;
  }
}

onMounted(() => {
  window.addEventListener("keydown", handleKeydown);
  window.addEventListener("keyup", handleKeyup);
  void bootstrap();
});

onBeforeUnmount(() => {
  window.removeEventListener("keydown", handleKeydown);
  window.removeEventListener("keyup", handleKeyup);
  if (pollTimer) {
    window.clearInterval(pollTimer);
  }
});
</script>

<template>
  <div class="app">
    <header class="app-header">
      <div>
        <div class="app-title">FlowVid 画布</div>
        <div class="app-meta">
          <span>项目：{{ projectName || "未命名" }}</span>
          <span class="app-meta-sep">·</span>
          <span>{{ statusLabel }}</span>
        </div>
      </div>
      <div class="toolbar">
        <button type="button" @click="runSelected">运行所选</button>
        <button type="button" @click="runAll">运行全部</button>
        <button type="button" @click="stopAllRuns">停止运行</button>
        <button type="button" @click="createGroup">分组</button>
        <button type="button" @click="ungroup">取消分组</button>
        <button type="button" @click="toggleLock">锁定/解锁</button>
        <button type="button" @click="removeSelected">删除</button>
        <select v-model="bulkType">
          <option value="text">文本</option>
          <option value="image">图像</option>
          <option value="video">视频</option>
          <option value="audio">音频</option>
          <option value="generic">通用</option>
        </select>
        <button type="button" @click="addNode">新增节点</button>
      </div>
    </header>

    <main class="main">
      <section class="canvas-shell">
        <div class="canvas-toolbar">
          <button type="button" @click="alignNodes('left')">左对齐</button>
          <button type="button" @click="alignNodes('center')">水平居中</button>
          <button type="button" @click="alignNodes('right')">右对齐</button>
          <button type="button" @click="alignNodes('top')">顶对齐</button>
          <button type="button" @click="alignNodes('middle')">垂直居中</button>
          <button type="button" @click="alignNodes('bottom')">底对齐</button>
          <button type="button" @click="distribute('horizontal')">水平分布</button>
          <button type="button" @click="distribute('vertical')">垂直分布</button>
          <button type="button" @click="snapToGrid = !snapToGrid">
            {{ snapToGrid ? "关闭网格吸附" : "开启网格吸附" }}
          </button>
        </div>

        <div
          ref="viewportRef"
          class="canvas-viewport"
          @pointerdown="onViewportPointerDown"
          @pointermove="onViewportPointerMove"
          @pointerup="onViewportPointerUp"
          @pointerleave="onViewportPointerUp"
          @wheel="onWheel"
          @contextmenu.prevent
        >
          <div class="canvas-content" :style="viewportStyle">
            <div class="grid" />

            <svg class="edges" :width="contentSize" :height="contentSize">
              <path
                v-for="edge in edgePaths"
                :key="edge.id"
                :d="edge.path"
                stroke="#4fd1ff"
                stroke-width="2"
                fill="none"
                opacity="0.7"
              />
              <path
                v-if="connectionPath"
                :d="connectionPath"
                stroke="#ffd252"
                stroke-width="2"
                fill="none"
                opacity="0.8"
                stroke-dasharray="6 6"
              />
            </svg>

            <div
              v-for="group in groupBoxes"
              :key="group.id"
              class="group"
              :style="{
                left: `${group.x + contentOrigin.x}px`,
                top: `${group.y + contentOrigin.y}px`,
                width: `${group.width}px`,
                height: `${group.height}px`,
              }"
            >
              <div class="group-label" @pointerdown="onGroupPointerDown(group.id, $event)">
                {{ group.title }}
              </div>
            </div>

            <div
              v-for="node in nodes"
              :key="node.id"
              class="node"
              :class="{ selected: isSelected(node.id), locked: node.locked }"
              :style="{
                left: `${node.x + contentOrigin.x}px`,
                top: `${node.y + contentOrigin.y}px`,
                width: `${node.width}px`,
                height: `${node.height}px`,
              }"
              @pointerdown="onNodePointerDown(node, $event)"
            >
              <div class="node-header">
                <span>{{ node.title }}</span>
                <span class="node-status">
                  <span class="status-dot" :style="{ background: statusColor[node.status] }" />
                  {{ node.status }}
                </span>
              </div>
              <div class="node-body">
                <div>类型：{{ node.type }}</div>
                <div>{{ node.params.prompt }}</div>
                <div v-if="node.result" class="preview-box">
                  <template v-if="node.result.kind === 'text'">
                    {{ node.result.value }}
                  </template>
                  <template v-else>
                    <strong>{{ node.result.value }}</strong>
                    <a
                      v-if="node.result.mediaUrl"
                      :href="node.result.mediaUrl"
                      target="_blank"
                      rel="noreferrer"
                    >
                      打开素材
                    </a>
                  </template>
                </div>
              </div>
              <div
                class="handle input"
                @pointerup="onHandlePointerUp(node, 'input', $event)"
              />
              <div
                class="handle output"
                @pointerdown="onHandlePointerDown(node, 'output', $event)"
              />
            </div>

            <div
              v-if="selectionBox.active"
              class="selection-box"
              :style="{
                left: `${Math.min(selectionBox.start.x, selectionBox.end.x) + contentOrigin.x}px`,
                top: `${Math.min(selectionBox.start.y, selectionBox.end.y) + contentOrigin.y}px`,
                width: `${Math.abs(selectionBox.start.x - selectionBox.end.x)}px`,
                height: `${Math.abs(selectionBox.start.y - selectionBox.end.y)}px`,
              }"
            />

            <div
              v-for="guide in guides"
              :key="`${guide.axis}-${guide.value}`"
              class="guide-line"
              :style="guide.axis === 'x'
                ? {
                    left: `${guide.value + contentOrigin.x}px`,
                    top: `0px`,
                    width: `1px`,
                    height: `${contentSize}px`,
                  }
                : {
                    top: `${guide.value + contentOrigin.y}px`,
                    left: `0px`,
                    height: `1px`,
                    width: `${contentSize}px`,
                  }"
            />
          </div>
        </div>
      </section>

      <aside class="right-panel">
        <div class="panel-section">
          <div class="panel-title">选中内容</div>
          <div v-if="selectedNodes.length === 0">未选中节点。</div>
          <div v-else-if="selectedNodes.length === 1">
            <div class="panel-field">
              <label>标题</label>
              <input v-model="editor.title" />
            </div>
            <div class="panel-field">
              <label>类型</label>
              <select v-model="editor.type">
                <option value="text">文本</option>
                <option value="image">图像</option>
                <option value="video">视频</option>
                <option value="audio">音频</option>
                <option value="generic">通用</option>
              </select>
            </div>
            <div class="panel-field">
              <label>提示词</label>
              <textarea v-model="editor.prompt" />
            </div>
            <div class="panel-field">
              <label>状态</label>
              <div class="panel-chip">
                <span
                  class="status-dot"
                  :style="{ background: statusColor[selectedNode?.status || 'idle'] }"
                />
                {{ selectedNode?.status }}
              </div>
            </div>
            <div class="panel-field" v-if="selectedNode?.result">
              <label>结果预览</label>
              <div class="preview-box">
                <template v-if="selectedNode?.result?.kind === 'text'">
                  {{ selectedNode?.result?.value }}
                </template>
                <template v-else>
                  {{ selectedNode?.result?.value }}
                  <a
                    v-if="selectedNode?.result?.mediaUrl"
                    :href="selectedNode?.result?.mediaUrl"
                    target="_blank"
                    rel="noreferrer"
                  >
                    打开素材
                  </a>
                </template>
              </div>
            </div>
            <div class="panel-actions">
              <button type="button" @click="runSelected">运行节点</button>
              <button type="button" @click="toggleLock">
                {{ selectedNode?.locked ? "解锁" : "锁定" }}
              </button>
            </div>
          </div>
          <div v-else>
            <div>已选择 {{ selectedNodes.length }} 个节点。</div>
            <div class="panel-field">
              <label>批量提示词</label>
              <textarea v-model="bulkPrompt" placeholder="输入后将应用到所有选中节点" />
            </div>
            <div class="panel-field">
              <label>批量类型</label>
              <select v-model="bulkType">
                <option value="text">文本</option>
                <option value="image">图像</option>
                <option value="video">视频</option>
                <option value="audio">音频</option>
                <option value="generic">通用</option>
              </select>
            </div>
            <div class="panel-actions">
              <button type="button" @click="applyBulkEdit">应用批量修改</button>
              <button type="button" @click="toggleLock">批量锁定/解锁</button>
            </div>
            <div class="panel-field">
              <label>已选节点</label>
              <div>
                <span v-for="node in selectedNodes" :key="node.id" class="panel-chip">
                  {{ node.title }}
                </span>
              </div>
            </div>
          </div>
        </div>

        <div class="panel-section">
          <div class="panel-title">快捷键</div>
          <div class="shortcut-hint">
            Space 拖拽空白区域平移 · 滚轮缩放 · Ctrl/Cmd + G 分组 · Ctrl/Cmd + Shift + G 取消分组 · Ctrl/Cmd + L 锁定
            · Ctrl/Cmd + C/V 复制粘贴 · Delete 删除 · 方向键微调
          </div>
        </div>
      </aside>
    </main>
  </div>
</template>
