import { useState, useEffect } from 'react';
import { Layout } from '@/components/layout/Layout';
import { totpAPI } from '@/api/client';
import type { TOTPStatus, TOTPSecret } from '@/types';
import { Shield, Key, Copy, Check, AlertTriangle, Loader2, Eye, EyeOff, Trash2 } from 'lucide-react';
import { successToast, errorToast } from '@/components/Toast';

export function TOTPSettings() {
  const [status, setStatus] = useState<TOTPStatus | null>(null);
  const [loading, setLoading] = useState(true);
  const [secretData, setSecretData] = useState<TOTPSecret | null>(null);
  const [verificationCode, setVerificationCode] = useState('');
  const [showRecoveryCodes, setShowRecoveryCodes] = useState(false);
  const [recoveryCodes, setRecoveryCodes] = useState<string[]>([]);
  const [showSecret, setShowSecret] = useState(false);
  const [copied, setCopied] = useState(false);
  const [disabling, setDisabling] = useState(false);
  const [generating, setGenerating] = useState(false);
  const [verifying, setVerifying] = useState(false);

  useEffect(() => {
    fetchStatus();
  }, []);

  const fetchStatus = async () => {
    try {
      setLoading(true);
      const response = await totpAPI.getStatus();
      if (response.success && response.data) {
        setStatus(response.data);
      }
    } catch (error) {
      errorToast('加载TOTP状态失败');
    } finally {
      setLoading(false);
    }
  };

  const handleGenerateSecret = async () => {
    try {
      setGenerating(true);
      const response = await totpAPI.generateSecret();
      if (response.success && response.data) {
        setSecretData(response.data);
        setVerificationCode('');
      } else {
        errorToast(response.message || '生成密钥失败');
      }
    } catch (error) {
      errorToast('生成密钥失败');
    } finally {
      setGenerating(false);
    }
  };

  const handleVerifySetup = async () => {
    if (!verificationCode || verificationCode.length < 6) {
      errorToast('请输入有效的6位验证码');
      return;
    }

    try {
      setVerifying(true);
      const response = await totpAPI.verifySetup(verificationCode);
      if (response.success && response.data) {
        successToast('TOTP双因素认证已启用');
        setRecoveryCodes(response.data.recovery_codes || []);
        setShowRecoveryCodes(true);
        setSecretData(null);
        setVerificationCode('');
        await fetchStatus();
      } else {
        errorToast(response.message || '验证失败');
      }
    } catch (error) {
      errorToast('验证失败');
    } finally {
      setVerifying(false);
    }
  };

  const handleDisableTOTP = async () => {
    if (!confirm('确定要禁用TOTP双因素认证吗？禁用后账户安全性会降低。')) {
      return;
    }

    try {
      setDisabling(true);
      const response = await totpAPI.disable();
      if (response.success) {
        successToast('TOTP双因素认证已禁用');
        setSecretData(null);
        setRecoveryCodes([]);
        setShowRecoveryCodes(false);
        await fetchStatus();
      } else {
        errorToast(response.message || '禁用失败');
      }
    } catch (error) {
      errorToast('禁用失败');
    } finally {
      setDisabling(false);
    }
  };

  const copyToClipboard = async (text: string) => {
    try {
      await navigator.clipboard.writeText(text);
      setCopied(true);
      successToast('已复制到剪贴板');
      setTimeout(() => setCopied(false), 2000);
    } catch (error) {
      errorToast('复制失败');
    }
  };

  const copyAllRecoveryCodes = async () => {
    const codesText = recoveryCodes.join('\n');
    await copyToClipboard(codesText);
  };

  const cancelSetup = () => {
    setSecretData(null);
    setVerificationCode('');
  };

  if (loading) {
    return (
      <Layout>
        <div className="flex items-center justify-center py-12">
          <Loader2 className="w-8 h-8 text-primary-500 animate-spin" />
        </div>
      </Layout>
    );
  }

  return (
    <Layout>
      <div className="space-y-6 max-w-2xl">
        {/* 头部 */}
        <div className="flex items-center gap-3">
          <div className="w-10 h-10 rounded-lg bg-primary-500/20 flex items-center justify-center">
            <Shield className="w-5 h-5 text-primary-500" />
          </div>
          <div>
            <h1 className="text-xl font-bold text-white">双因素认证 (TOTP)</h1>
            <p className="text-sm text-dark-400">启用TOTP双因素认证，增强账户安全性</p>
          </div>
        </div>

        {/* 状态卡片 */}
        <div className={`p-6 rounded-xl border ${
          status?.enabled
            ? 'bg-green-500/10 border-green-500/30'
            : 'bg-dark-800 border-dark-700'
        }`}>
          <div className="flex items-center justify-between">
            <div className="flex items-center gap-3">
              <div className={`w-3 h-3 rounded-full ${
                status?.enabled ? 'bg-green-500' : 'bg-dark-500'
              }`} />
              <div>
                <p className="font-medium text-white">
                  {status?.enabled ? '已启用' : '未启用'}
                </p>
                <p className="text-sm text-dark-400">
                  {status?.enabled
                    ? 'TOTP双因素认证已启用，每次登录需要输入验证码'
                    : '启用TOTP后，登录时需要额外输入动态验证码'}
                </p>
              </div>
            </div>
            {status?.enabled ? (
              <button
                onClick={handleDisableTOTP}
                disabled={disabling}
                className="flex items-center gap-2 px-4 py-2 bg-red-500 hover:bg-red-600 disabled:opacity-50 text-white rounded-lg transition-colors"
              >
                {disabling ? (
                  <Loader2 className="w-4 h-4 animate-spin" />
                ) : (
                  <Trash2 className="w-4 h-4" />
                )}
                禁用TOTP
              </button>
            ) : (
              <button
                onClick={handleGenerateSecret}
                disabled={generating}
                className="flex items-center gap-2 px-4 py-2 bg-primary-500 hover:bg-primary-600 disabled:opacity-50 text-white rounded-lg transition-colors"
              >
                {generating ? (
                  <Loader2 className="w-4 h-4 animate-spin" />
                ) : (
                  <Key className="w-4 h-4" />
                )}
                启用TOTP
              </button>
            )}
          </div>
        </div>

        {/* 设置向导 - 生成密钥 */}
        {secretData && !status?.enabled && (
          <div className="bg-dark-800 rounded-xl border border-dark-700 overflow-hidden">
            <div className="p-6 border-b border-dark-700">
              <h2 className="font-semibold text-white mb-2">步骤1：添加账户到认证器应用</h2>
              <p className="text-sm text-dark-400">
                使用Google Authenticator、Microsoft Authenticator或其他支持TOTP的应用扫描二维码
              </p>
            </div>

            <div className="p-6 space-y-4">
              {/* 二维码显示区域 */}
              <div className="flex flex-col sm:flex-row items-center gap-6">
                <div className="w-48 h-48 bg-white rounded-lg flex items-center justify-center">
                  <div className="text-center text-dark-800 text-sm">
                    <p>二维码</p>
                    <p className="text-xs mt-2">（实际项目中显示）</p>
                  </div>
                </div>

                <div className="flex-1 space-y-3">
                  <div>
                    <p className="text-sm text-dark-400 mb-2">或手动输入密钥：</p>
                    <div className="flex items-center gap-2">
                      <code className="flex-1 px-3 py-2 bg-dark-700 rounded font-mono text-sm text-white">
                        {showSecret ? secretData.secret : '••••••••••••••••'}
                      </code>
                      <button
                        onClick={() => setShowSecret(!showSecret)}
                        className="p-2 bg-dark-700 hover:bg-dark-600 rounded-lg transition-colors"
                      >
                        {showSecret ? (
                          <EyeOff className="w-4 h-4 text-dark-300" />
                        ) : (
                          <Eye className="w-4 h-4 text-dark-300" />
                        )}
                      </button>
                      <button
                        onClick={() => copyToClipboard(secretData.secret)}
                        className="p-2 bg-dark-700 hover:bg-dark-600 rounded-lg transition-colors"
                      >
                        {copied ? (
                          <Check className="w-4 h-4 text-green-500" />
                        ) : (
                          <Copy className="w-4 h-4 text-dark-300" />
                        )}
                      </button>
                    </div>
                  </div>
                  <p className="text-xs text-dark-500">
                    密钥类型：TOTP，时间步长：30秒，算法：SHA1，位数：6
                  </p>
                </div>
              </div>
            </div>

            <div className="p-6 border-t border-dark-700">
              <h2 className="font-semibold text-white mb-2">步骤2：验证验证码</h2>
              <p className="text-sm text-dark-400 mb-4">
                输入认证器应用中显示的6位验证码，验证设置是否正确
              </p>

              <div className="flex flex-col sm:flex-row gap-3">
                <input
                  type="text"
                  value={verificationCode}
                  onChange={(e) => setVerificationCode(e.target.value.replace(/\D/g, '').slice(0, 6))}
                  placeholder="输入6位验证码"
                  className="flex-1 px-4 py-2 bg-dark-700 border border-dark-600 rounded-lg text-white placeholder-dark-500 focus:outline-none focus:border-primary-500 font-mono text-center text-xl tracking-widest"
                  maxLength={6}
                />
                <button
                  onClick={handleVerifySetup}
                  disabled={verifying || verificationCode.length < 6}
                  className="px-6 py-2 bg-primary-500 hover:bg-primary-600 disabled:opacity-50 disabled:cursor-not-allowed text-white rounded-lg transition-colors font-medium"
                >
                  {verifying ? (
                    <Loader2 className="w-4 h-4 animate-spin mx-auto" />
                  ) : (
                    '验证并启用'
                  )}
                </button>
                <button
                  onClick={cancelSetup}
                  className="px-6 py-2 bg-dark-700 hover:bg-dark-600 text-white rounded-lg transition-colors"
                >
                  取消
                </button>
              </div>
            </div>
          </div>
        )}

        {/* 恢复码显示 */}
        {showRecoveryCodes && recoveryCodes.length > 0 && (
          <div className="bg-amber-500/10 border border-amber-500/30 rounded-xl overflow-hidden">
            <div className="p-6 border-b border-amber-500/20">
              <div className="flex items-start gap-3">
                <AlertTriangle className="w-6 h-6 text-amber-500 flex-shrink-0 mt-0.5" />
                <div>
                  <h3 className="font-semibold text-white">重要：请保存这些恢复码</h3>
                  <p className="text-sm text-amber-200/80 mt-1">
                    如果您无法使用认证器应用，可以使用这些恢复码来访问账户。
                    每个恢复码只能使用一次，请妥善保存。
                  </p>
                </div>
              </div>
            </div>

            <div className="p-6">
              <div className="grid grid-cols-2 gap-3 mb-4">
                {recoveryCodes.map((code, index) => (
                  <div
                    key={index}
                    className="px-3 py-2 bg-dark-800 rounded font-mono text-sm text-white"
                  >
                    {code}
                  </div>
                ))}
              </div>

              <button
                onClick={copyAllRecoveryCodes}
                className="flex items-center gap-2 px-4 py-2 bg-dark-700 hover:bg-dark-600 text-white rounded-lg transition-colors"
              >
                <Copy className="w-4 h-4" />
                复制所有恢复码
              </button>
            </div>
          </div>
        )}

        {/* 安全提示 */}
        <div className="bg-dark-800 rounded-xl border border-dark-700 p-6">
          <h3 className="font-semibold text-white mb-3">安全提示</h3>
          <ul className="space-y-2 text-sm text-dark-300">
            <li className="flex items-start gap-2">
              <span className="text-primary-500">•</span>
              使用支持TOTP的认证器应用，如Google Authenticator、Microsoft Authenticator、Authy等
            </li>
            <li className="flex items-start gap-2">
              <span className="text-primary-500">•</span>
              不要在多个设备上同步相同的TOTP密钥
            </li>
            <li className="flex items-start gap-2">
              <span className="text-primary-500">•</span>
              请妥善保存恢复码，建议打印并存放在安全的地方
            </li>
            <li className="flex items-start gap-2">
              <span className="text-primary-500">•</span>
              如果您的设备丢失或被盗，请立即禁用TOTP并重新设置
            </li>
          </ul>
        </div>
      </div>
    </Layout>
  );
}
