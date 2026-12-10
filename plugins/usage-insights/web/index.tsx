import {
  Info,
  Lock,
  Settings2,
  Sparkles,
  TrendingUp,
  UserX,
  Users,
} from "lucide-react";
import { useState } from "react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import {
  BarList,
  ColumnChart,
  Legend,
  SegmentedBar,
  SERIES,
} from "@/components/chart";
import { Dialog, Field, inputClass, WriteError } from "@/components/dialog";
import {
  Button,
  Card,
  Empty,
  PageHeader,
  Query,
  Segmented,
  Stat,
  Table,
  Td,
  Th,
  WriteButton,
} from "@/components/ui";
import { clientName } from "@/builtin/labels";
import { modelsOnRoutes } from "@/builtin/routes";
import { api, useApi, useWrite } from "@/lib/api";
import { useFormat } from "@/lib/format";
import { useSession } from "@/lib/session";
import type { ApiKey, Member, Model, Page, UsageClassifier } from "@/lib/types";
import type { WebPlugin } from "@/plugins/types";
import en from "./locales/en.json";
import zh from "./locales/zh-CN.json";

/** Fixed category order: the color follows the category, never its rank. */
const CATEGORIES = [
  "coding",
  "analysis",
  "writing",
  "research",
  "translation",
  "support",
  "other",
] as const;
const COLOR: Record<string, string> = Object.fromEntries(
  CATEGORIES.map((c, i) => [c, SERIES[i]]),
);

interface Summary {
  days: number;
  members: number;
  active: number;
  /** Oldest first; the last week may still be running. */
  weekly: { week: string; active: number; spend_usd: number }[];
  /** Lowest adoption first. Shares split labeled spend by category. */
  departments: {
    id: string;
    name: string;
    members: number;
    active: number;
    spend_usd: number;
    shares: Record<string, number>;
  }[];
  /** Key "" is requests from before the tool was recorded. */
  tools: {
    key: string;
    members: number;
    requests: number;
    spend_usd: number;
  }[];
  idle_count: number;
  never_used: number;
  /** Never-used first, then the longest idle; empty when names are off. */
  idle: {
    id: string;
    name: string;
    department: string;
    last_active_at: string | null;
    key_count: number;
  }[];
  /** False when the use breakdown is switched off for this plugin. */
  uses: boolean;
  labels: boolean;
  /** The model that labels requests; null while keywords do. */
  classifier: UsageClassifier | null;
  categories: {
    key: string;
    share: number;
    spend_usd: number;
    requests: number;
  }[];
  unlabeled: { spend_usd: number; requests: number };
}

const P = "plugins.usage-insights";

function UsageInsightsPage() {
  const { t } = useTranslation();
  const f = useFormat();
  const [days, setDays] = useState<"7" | "30">("30");
  const summary = useApi<Summary>("plugins/usage-insights/summary", { days });

  return (
    <>
      <PageHeader
        title={t(`${P}.title`)}
        description={t(`${P}.description`)}
        actions={
          <Segmented
            label={t(`${P}.period`)}
            value={days}
            onChange={setDays}
            options={[
              { value: "7", label: t(`${P}.lastDays`, { days: 7 }) },
              { value: "30", label: t(`${P}.lastDays`, { days: 30 }) },
            ]}
          />
        }
      />
      <Query query={summary} rows={10}>
        {(s) => {
          const weeks = s.weekly.length;
          // The current week is still running; compare whole weeks.
          const full = s.weekly.slice(0, -1);
          const lastFull = full[full.length - 1];
          const firstFull = full[0];
          return (
            <div className="space-y-5">
              <div className="grid gap-3 sm:grid-cols-3">
                <Stat
                  icon={Users}
                  label={t(`${P}.active`)}
                  value={`${f.num(s.active)} / ${f.num(s.members)}`}
                  hint={t(`${P}.activeHint`, {
                    rate: f.percent(s.members ? s.active / s.members : 0),
                    days: s.days,
                  })}
                />
                <Stat
                  icon={UserX}
                  label={t(`${P}.idle`)}
                  value={f.num(s.idle_count)}
                  hint={
                    s.idle_count === 0
                      ? t(`${P}.idleNone`)
                      : t(`${P}.idleHint`, { count: s.never_used })
                  }
                />
                <Stat
                  icon={TrendingUp}
                  label={t(`${P}.weekNow`)}
                  value={lastFull ? f.num(lastFull.active) : "—"}
                  hint={
                    firstFull && lastFull && firstFull !== lastFull
                      ? t(`${P}.weekNowHint`, {
                          weeks: full.length - 1,
                          before: f.num(firstFull.active),
                        })
                      : undefined
                  }
                />
              </div>

              <Card
                title={t(`${P}.weekly`)}
                description={t(`${P}.weeklyHint`, { weeks })}
              >
                <ColumnChart
                  label={t(`${P}.weekly`)}
                  data={s.weekly.map((w, i) => ({
                    key: w.week,
                    label:
                      i === weeks - 1
                        ? t(`${P}.thisWeek`)
                        : t(`${P}.weekLabel`, { date: f.day(w.week) }),
                    value: w.active,
                  }))}
                  format={(v) => t(`${P}.people`, { count: v })}
                  axisFormat={f.num}
                  height={200}
                />
              </Card>

              <div className="grid gap-5 lg:grid-cols-2">
                <Card
                  title={t(`${P}.departments`)}
                  description={t(`${P}.departmentsHint`, { days: s.days })}
                >
                  <BarList
                    rows={s.departments.map((d) => ({
                      key: d.id || "none",
                      label: d.name || t(`${P}.noDepartment`),
                      value: d.members ? d.active / d.members : 0,
                      title: t(`${P}.deptTitle`, {
                        active: d.active,
                        members: d.members,
                        spend: f.usd0(d.spend_usd),
                      }),
                    }))}
                    format={f.percent}
                    max={1}
                  />
                </Card>
                <Card
                  title={t(`${P}.tools`)}
                  description={t(`${P}.toolsHint`, { days: s.days })}
                >
                  {s.tools.length === 0 ? (
                    <Empty />
                  ) : (
                    <BarList
                      rows={s.tools.map((tool) => ({
                        key: tool.key || "none",
                        label: tool.key ? (
                          clientName(t, tool.key)
                        ) : (
                          <span title={t(`${P}.notRecordedHint`)}>
                            {t(`${P}.notRecorded`)}
                          </span>
                        ),
                        value: tool.members,
                        title: t(`${P}.toolTitle`, {
                          spend: f.usd(tool.spend_usd),
                          requests: f.num(tool.requests),
                        }),
                      }))}
                      format={(v) => t(`${P}.people`, { count: v })}
                    />
                  )}
                </Card>
              </div>

              {s.idle.length > 0 && (
                <Card
                  title={t(`${P}.idleTable`)}
                  description={t(`${P}.idleTableHint`)}
                  flush
                >
                  <Table>
                    <thead>
                      <tr>
                        <Th>{t(`${P}.member`)}</Th>
                        <Th>{t(`${P}.department`)}</Th>
                        <Th>{t(`${P}.lastActive`)}</Th>
                        <Th align="right">{t(`${P}.keys`)}</Th>
                      </tr>
                    </thead>
                    <tbody>
                      {s.idle.map((m) => (
                        <tr key={m.id}>
                          <Td>
                            <Link
                              to={`/members/${m.id}`}
                              className="text-ink hover:underline"
                            >
                              {m.name}
                            </Link>
                          </Td>
                          <Td>{m.department || t(`${P}.noDepartment`)}</Td>
                          <Td>
                            {m.last_active_at === null ? (
                              <span className="text-muted">
                                {t(`${P}.never`)}
                              </span>
                            ) : (
                              <span title={f.date(m.last_active_at)}>
                                {f.relative(m.last_active_at)}
                              </span>
                            )}
                          </Td>
                          <Td align="right">{f.num(m.key_count)}</Td>
                        </tr>
                      ))}
                    </tbody>
                  </Table>
                </Card>
              )}

              {s.uses && <Uses summary={s} />}
            </div>
          );
        }}
      </Query>
    </>
  );
}

/** What requests are for, overall and per department. */
function Uses({ summary: s }: { summary: Summary }) {
  const { t } = useTranslation();
  const f = useFormat();
  const name = (c: string) => t(`${P}.categories.${c}`);
  const legend = CATEGORIES.map((c) => ({
    key: c,
    label: name(c),
    color: COLOR[c],
  }));
  const byKey = new Map(s.categories.map((c) => [c.key, c]));
  const labeled = s.categories.reduce((sum, c) => sum + c.requests, 0);
  const departments = s.departments
    .filter((d) => d.spend_usd > 0)
    .sort((a, b) => b.spend_usd - a.spend_usd);
  const session = useSession();
  const manage = session.mode === "admin" || session.mode === "guest";
  const [choosing, setChoosing] = useState(false);
  return (
    <Card
      title={t(`${P}.uses`)}
      description={t(`${P}.usesHint`)}
      actions={
        <span className="inline-flex items-center gap-1.5 text-xs text-muted">
          <Lock className="size-3" aria-hidden />
          {t(`${P}.privacy`)}
        </span>
      }
    >
      {!s.labels && (
        <p className="mb-4 flex items-center gap-2 rounded-lg bg-warn-soft px-3 py-2 text-xs text-ink-soft">
          <Info className="size-3.5 shrink-0 text-warn" aria-hidden />
          {t(`${P}.usesOff`)}
          <Link to="/settings" className="font-medium text-ink hover:underline">
            {t(`${P}.usesOffLink`)}
          </Link>
        </p>
      )}
      {s.labels && (
        <div className="mb-4 space-y-2">
          <div className="flex flex-wrap items-center justify-between gap-2 rounded-lg border border-line px-3 py-2 text-xs text-ink-soft">
            <span className="inline-flex items-center gap-1.5">
              <Sparkles className="size-3.5 shrink-0 text-muted" aria-hidden />
              {s.classifier
                ? t(`${P}.method.model`, { model: s.classifier.model })
                : t(`${P}.method.keywords`)}
            </span>
            {manage && (
              <WriteButton icon={Settings2} onClick={() => setChoosing(true)}>
                {t(`${P}.method.change`)}
              </WriteButton>
            )}
          </div>
          {s.classifier?.status === "key_unavailable" && (
            <p className="flex items-center gap-2 rounded-lg bg-warn-soft px-3 py-2 text-xs text-ink-soft">
              <Info className="size-3.5 shrink-0 text-warn" aria-hidden />
              {t(`${P}.method.unavailable`)}
            </p>
          )}
        </div>
      )}
      {choosing && (
        <ClassifierDialog
          current={s.classifier}
          onClose={() => setChoosing(false)}
        />
      )}
      {labeled === 0 ? (
        <Empty>{t(`${P}.empty`)}</Empty>
      ) : (
        <>
          <Legend items={legend} />
          <div className="mt-3">
            <SegmentedBar
              label={t(`${P}.uses`)}
              parts={CATEGORIES.map((c) => ({
                key: c,
                label: name(c),
                value: byKey.get(c)?.spend_usd ?? 0,
                color: COLOR[c],
              }))}
              detail={(p, share) =>
                `${p.label} · ${f.percent(share)} · ${f.usd(p.value)}`
              }
            />
          </div>
          <h3 className="mt-6 mb-3 text-xs font-medium text-muted">
            {t(`${P}.byDepartment`)}
          </h3>
          <ul className="space-y-3">
            {departments.map((d) => (
              <li
                key={d.id || "none"}
                className="grid gap-2 md:grid-cols-[10rem_1fr] md:items-center"
              >
                <div className="text-[13px]">
                  <div className="font-medium text-ink">
                    {d.name || t(`${P}.noDepartment`)}
                  </div>
                  <div className="text-xs text-muted tabular-nums">
                    {f.usd(d.spend_usd)}
                  </div>
                </div>
                <SegmentedBar
                  label={d.name || t(`${P}.noDepartment`)}
                  parts={CATEGORIES.map((c) => ({
                    key: c,
                    label: name(c),
                    value: d.shares[c] ?? 0,
                    color: COLOR[c],
                  }))}
                  detail={(p, share) =>
                    `${d.name || t(`${P}.noDepartment`)} · ${p.label} · ${f.percent(share)}`
                  }
                />
              </li>
            ))}
          </ul>
          {s.unlabeled.requests > 0 && (
            <p className="mt-4 text-xs text-muted">
              {t(`${P}.unlabeled`, {
                requests: f.num(s.unlabeled.requests),
                spend: f.usd(s.unlabeled.spend_usd),
              })}
            </p>
          )}
        </>
      )}
    </Card>
  );
}

/** Text models answer per token; image and video models do not. */
const isTextModel = (m: Model) =>
  m.input_per_mtok_usd > 0 || m.output_per_mtok_usd > 0;

/** The models a key can call: on its routes and within its own list. */
function keyModels(k: ApiKey | undefined, models: Model[]): Model[] {
  if (!k) return [];
  const routes = k.routing_strategy ? [] : [k.group, ...k.fallback_groups];
  const onRoutes = new Set(modelsOnRoutes(models, routes.filter(Boolean)));
  return models
    .filter(
      (m) =>
        isTextModel(m) &&
        onRoutes.has(m.id) &&
        (k.models.length === 0 || k.models.includes(m.id)),
    )
    .sort(
      (a, b) =>
        a.input_per_mtok_usd +
        a.output_per_mtok_usd -
        (b.input_per_mtok_usd + b.output_per_mtok_usd),
    );
}

/** A cheap, fast model suits a one-word answer. */
function suggestedModel(list: Model[]): string {
  return (list.find((m) => m.tier === "fast") ?? list[0])?.id ?? "";
}

/**
 * Choose the enterprise-wide key and model that label what requests are
 * for, or go back to keywords. The calls are paid from the company
 * balance and stop at the key's limits.
 */
function ClassifierDialog(props: {
  current: UsageClassifier | null;
  onClose: () => void;
}) {
  const { t } = useTranslation();
  const f = useFormat();
  // The owner's keys are the enterprise's own, filed under no member.
  const members = useApi<Page<Member>>("members", {
    page_size: 100,
    status: "active",
  });
  const ownerId = members.data?.items.find((m) => m.role === "owner")?.id;
  const keys = useApi<Page<ApiKey>>(
    "keys",
    { member_id: ownerId ?? "", page_size: 100 },
    Boolean(ownerId),
  );
  const models = useApi<Model[]>("models");
  const usable = (keys.data?.items ?? []).filter(
    (k) => k.status === "active" || k.id === props.current?.key_id,
  );
  const [keyId, setKeyId] = useState(props.current?.key_id ?? "");
  const chosenKey =
    keyId || usable.find((k) => k.status === "active")?.id || "";
  const k = usable.find((x) => x.id === chosenKey);
  const list = keyModels(k, models.data ?? []);
  const [model, setModel] = useState(props.current?.model ?? "");
  const chosenModel = list.some((m) => m.id === model)
    ? model
    : suggestedModel(list);
  const save = useWrite((v: { key_id: string; model: string }) =>
    api.put("settings/features", { usage_classifier: v }),
  );
  const loading = members.isLoading || keys.isLoading || models.isLoading;
  const price = (m: Model) =>
    t(`${P}.classifier.price`, {
      input: f.usdPrecise(m.input_per_mtok_usd),
      output: f.usdPrecise(m.output_per_mtok_usd),
    });
  return (
    <Dialog
      open
      wide
      onClose={props.onClose}
      title={t(`${P}.classifier.title`)}
      description={t(`${P}.classifier.description`)}
      footer={
        <>
          {props.current && (
            <Button
              disabled={save.isPending}
              onClick={() =>
                save.mutate(
                  { key_id: "", model: "" },
                  { onSuccess: props.onClose },
                )
              }
            >
              {t(`${P}.classifier.useKeywords`)}
            </Button>
          )}
          <Button onClick={props.onClose}>{t("common.cancel")}</Button>
          <Button
            variant="primary"
            disabled={save.isPending || !chosenKey || !chosenModel}
            onClick={() =>
              save.mutate(
                { key_id: chosenKey, model: chosenModel },
                { onSuccess: props.onClose },
              )
            }
          >
            {t("common.save")}
          </Button>
        </>
      }
    >
      <div className="space-y-4">
        <ul className="list-disc space-y-1 pl-5 text-xs text-ink-soft">
          <li>{t(`${P}.classifier.sent`)}</li>
          <li>{t(`${P}.classifier.coding`)}</li>
          <li>{t(`${P}.classifier.billing`)}</li>
          <li>{t(`${P}.classifier.fallback`)}</li>
        </ul>
        {loading ? (
          <p className="text-sm text-muted">{t(`${P}.classifier.loading`)}</p>
        ) : usable.length === 0 ? (
          <p className="flex flex-wrap items-center gap-2 rounded-lg bg-warn-soft px-3 py-2 text-xs text-ink-soft">
            <Info className="size-3.5 shrink-0 text-warn" aria-hidden />
            {t(`${P}.classifier.noKeys`)}
            <Link to="/keys" className="font-medium text-ink hover:underline">
              {t(`${P}.classifier.toKeys`)}
            </Link>
          </p>
        ) : (
          <>
            <Field
              label={t(`${P}.classifier.key`)}
              hint={t(`${P}.classifier.keyHint`)}
            >
              {(id) => (
                <select
                  id={id}
                  value={chosenKey}
                  onChange={(e) => setKeyId(e.target.value)}
                  className={inputClass}
                >
                  {usable.map((x) => (
                    <option key={x.id} value={x.id}>
                      {x.name} · {x.masked}
                      {x.limit_usd !== null
                        ? ` · ${t(`${P}.classifier.limit`, { spent: f.usd(x.spend_usd), limit: f.usd(x.limit_usd) })}`
                        : ` · ${t(`${P}.classifier.noLimit`)}`}
                    </option>
                  ))}
                </select>
              )}
            </Field>
            <Field
              label={t(`${P}.classifier.model`)}
              hint={t(`${P}.classifier.modelHint`)}
            >
              {(id) =>
                list.length === 0 ? (
                  <p id={id} className="text-xs text-bad">
                    {t(`${P}.classifier.noModels`)}
                  </p>
                ) : (
                  <select
                    id={id}
                    value={chosenModel}
                    onChange={(e) => setModel(e.target.value)}
                    className={inputClass}
                  >
                    {list.map((m) => (
                      <option key={m.id} value={m.id}>
                        {m.id} · {price(m)}
                      </option>
                    ))}
                  </select>
                )
              }
            </Field>
          </>
        )}
        <WriteError error={save.error} />
      </div>
    </Dialog>
  );
}

const plugin: WebPlugin = {
  id: "usage-insights",
  nav: [
    {
      to: "/insights/usage",
      label: "plugins.usage-insights.nav",
      icon: Users,
      section: "insights",
    },
  ],
  routes: [{ path: "insights/usage", element: <UsageInsightsPage /> }],
  locales: { en, "zh-CN": zh },
};

export default plugin;
