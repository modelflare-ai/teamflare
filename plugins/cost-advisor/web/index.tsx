import { ArrowRight, Lightbulb, PiggyBank } from "lucide-react";
import { useTranslation } from "react-i18next";
import { Link } from "react-router";
import {
  Badge,
  Card,
  Empty,
  PageHeader,
  Query,
  type Tone,
} from "@/components/ui";
import { useApi } from "@/lib/api";
import { useFormat } from "@/lib/format";
import type { WebPlugin } from "@/plugins/types";
import en from "./locales/en.json";
import zh from "./locales/zh-CN.json";

interface Suggestion {
  id: string;
  kind:
    | "cache_rebuilds"
    | "small_on_flagship"
    | "idle_keys"
    | "budget_pressure";
  severity: "high" | "medium" | "low";
  saving_usd: number;
  params: Record<string, string | number>;
  targets?: string[];
}

interface Report {
  period_days: number;
  spend_usd: number;
  total_saving_usd: number;
  suggestions: Suggestion[];
  min_cache_write: number;
  small_input: number;
  small_output: number;
}

/** Where an administrator acts on a finding, when the console can help. */
const ACTION: Partial<
  Record<Suggestion["kind"], { to: string; label: string }>
> = {
  small_on_flagship: { to: "/departments", label: "departments" },
  idle_keys: { to: "/keys", label: "keys" },
  budget_pressure: { to: "/departments", label: "budget" },
};

/** How many names a finding lists before "and N more". */
const SHOWN_TARGETS = 10;

const SEVERITY_TONE: Record<Suggestion["severity"], Tone> = {
  high: "bad",
  medium: "warn",
  low: "neutral",
};

function CostAdvisorPage() {
  const { t } = useTranslation();
  const f = useFormat();
  const report = useApi<Report>("plugins/cost-advisor/suggestions");
  return (
    <>
      <PageHeader
        title={t("plugins.cost-advisor.title")}
        description={t("plugins.cost-advisor.description")}
      />
      <Query query={report} rows={8}>
        {(r) => (
          <div className="space-y-5">
            <Card>
              <div className="flex flex-wrap items-end justify-between gap-4">
                <div>
                  <div className="text-xs text-muted">
                    {t("plugins.cost-advisor.potential", {
                      days: r.period_days,
                    })}
                  </div>
                  <div className="mt-1 text-5xl font-semibold tracking-tight text-ink">
                    {f.usd0(r.total_saving_usd)}
                  </div>
                  <div className="mt-2 text-xs text-muted">
                    {t("plugins.cost-advisor.ofSpend", {
                      percent:
                        r.spend_usd > 0
                          ? f.percent(r.total_saving_usd / r.spend_usd)
                          : "—",
                      spend: f.usd0(r.spend_usd),
                    })}
                  </div>
                </div>
                <PiggyBank className="size-10 text-faint" aria-hidden />
              </div>
            </Card>
            {r.suggestions.length === 0 && (
              <Empty>{t("plugins.cost-advisor.none")}</Empty>
            )}
            <ul className="space-y-3">
              {r.suggestions.map((s) => {
                const params = {
                  ...s.params,
                  spend:
                    typeof s.params.spend === "number"
                      ? f.usd0(s.params.spend)
                      : s.params.spend,
                  used:
                    typeof s.params.used === "number"
                      ? f.usd0(s.params.used)
                      : s.params.used,
                  limit:
                    typeof s.params.limit === "number"
                      ? f.usd0(s.params.limit)
                      : s.params.limit,
                  requests:
                    typeof s.params.requests === "number"
                      ? f.num(s.params.requests)
                      : s.params.requests,
                  minWrite: f.num(Number(s.params.min_write ?? 0)),
                  maxInput: f.num(Number(s.params.max_input ?? 0)),
                  maxOutput: f.num(Number(s.params.max_output ?? 0)),
                };
                const action = ACTION[s.kind];
                const targets = s.targets ?? [];
                return (
                  <li key={s.id}>
                    <Card>
                      <div className="flex flex-wrap items-start justify-between gap-4">
                        <div className="flex min-w-0 flex-1 gap-3">
                          <Lightbulb
                            className="mt-0.5 size-4 shrink-0 text-muted"
                            aria-hidden
                          />
                          <div className="min-w-0">
                            <div className="flex flex-wrap items-center gap-2">
                              <span className="font-medium text-ink">
                                {t(
                                  `plugins.cost-advisor.kinds.${s.kind}.title`,
                                  params,
                                )}
                              </span>
                              <Badge tone={SEVERITY_TONE[s.severity]}>
                                {t(
                                  `plugins.cost-advisor.severity.${s.severity}`,
                                )}
                              </Badge>
                            </div>
                            <p className="mt-1 text-[13px] leading-5 text-ink-soft">
                              {t(
                                `plugins.cost-advisor.kinds.${s.kind}.body`,
                                params,
                              )}
                            </p>
                            {targets.length > 0 && (
                              <div className="mt-2.5 flex flex-wrap items-center gap-1.5">
                                {targets.slice(0, SHOWN_TARGETS).map((name) => (
                                  <Badge key={name}>{name}</Badge>
                                ))}
                                {targets.length > SHOWN_TARGETS && (
                                  <span className="text-xs text-muted">
                                    {t("plugins.cost-advisor.more", {
                                      count: targets.length - SHOWN_TARGETS,
                                    })}
                                  </span>
                                )}
                              </div>
                            )}
                            {action && (
                              <Link
                                to={action.to}
                                className="mt-2.5 inline-flex items-center gap-1 text-xs font-medium text-ink-soft hover:text-ink"
                              >
                                {t(
                                  `plugins.cost-advisor.actions.${action.label}`,
                                )}
                                <ArrowRight className="size-3" aria-hidden />
                              </Link>
                            )}
                          </div>
                        </div>
                        <div className="text-right">
                          {s.saving_usd > 0 ? (
                            <>
                              <div className="text-lg font-semibold text-ok tabular-nums">
                                {f.usd0(s.saving_usd)}
                              </div>
                              <div className="text-xs text-muted">
                                {t("plugins.cost-advisor.perPeriod", {
                                  days: r.period_days,
                                })}
                              </div>
                            </>
                          ) : (
                            <div className="text-xs text-muted">
                              {t("plugins.cost-advisor.noSaving")}
                            </div>
                          )}
                        </div>
                      </div>
                    </Card>
                  </li>
                );
              })}
            </ul>
            <p className="text-xs leading-5 text-faint">
              {t("plugins.cost-advisor.method", {
                minWrite: f.num(r.min_cache_write),
                maxInput: f.num(r.small_input),
                maxOutput: f.num(r.small_output),
              })}
            </p>
          </div>
        )}
      </Query>
    </>
  );
}

const plugin: WebPlugin = {
  id: "cost-advisor",
  nav: [
    {
      to: "/insights/cost",
      label: "plugins.cost-advisor.nav",
      icon: PiggyBank,
      section: "insights",
    },
  ],
  routes: [{ path: "insights/cost", element: <CostAdvisorPage /> }],
  locales: { en, "zh-CN": zh },
};

export default plugin;
