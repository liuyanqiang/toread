import { Button } from 'antd';
import { ArrowRightOutlined } from '@ant-design/icons';
import { PageHeading, ResourceIcon } from '../ui';
import './governance.css';

const features = [
  ['login', '登录记录', '按账号和时间查询登录成功、失败和退出事件。'],
  ['sessions', '访问来源', '查看来源 IP、浏览器和设备，核对陌生登录。'],
  ['safety', '异常登录', '汇总连续失败的尝试，查看失败原因和账号锁定情况。'],
];

export function LoginLogPlan({ title, canViewAudit, navigate }) {
  return (
    <>
      <PageHeading title={<>{title}<span className="page-count">待上线</span></>} description="追踪账号登录和退出的时间、来源与结果。" />
      <section className="surface governance-plan" aria-label="计划功能">
        <h2>计划功能</h2>
        <dl>
          {features.map(([icon, label, detail]) => (
            <div key={label}>
              <dt className="cell-title"><ResourceIcon icon={icon} />{label}</dt>
              <dd className="list-body">{detail}</dd>
            </div>
          ))}
        </dl>
        {canViewAudit && (
          <div className="table-footer">
            <span className="hint-text">目前可在操作日志中查看成功登录的记录。</span>
            <Button type="link" className="list-action" iconPosition="end" icon={<ArrowRightOutlined />}
              onClick={() => navigate('/audit', false, { action: '登录' })}>
              查看成功登录记录
            </Button>
          </div>
        )}
      </section>
    </>
  );
}
